#pragma once
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#ifdef ESP_PLATFORM
#include <mbedtls/sha256.h>
#else
#include <openssl/sha.h>
#endif

// FPM1 is an application, never an ESP image. All fields are little endian.
namespace fpm {
constexpr size_t Limit=4096, Header=208, Digest=32;
enum Op : uint8_t {
    Halt, Push, Load, Store, Add, Sub, Mul, Div, Mod, Eq, Ne, Lt, Le, Gt, Ge,
    Jump, JumpZero, Text, Number, Clear, Key, Delay, Rect, Ticks
};
inline uint32_t word(const uint8_t *p) {
    return uint32_t(p[0]) | uint32_t(p[1])<<8 | uint32_t(p[2])<<16 | uint32_t(p[3])<<24;
}
inline bool matchesHash(const uint8_t *p, size_t n, const uint8_t *expected) {
    uint8_t digest[32];
#ifdef ESP_PLATFORM
    if(mbedtls_sha256(p,n,digest,0)!=0) return false;
#else
    if(!SHA256(p,n,digest)) return false;
#endif
    return memcmp(digest,expected,32)==0;
}
inline bool field(const uint8_t *p,unsigned n,bool id=false) {
    if(!*p || p[n-1])return false;
    bool end=false;
    for(unsigned i=0;i<n;++i){
        unsigned c=p[i];
        if(!c){end=true;continue;}
        if(end || c<32 || c>126)return false;
        if(id && !(c>='a' && c<='z') && !(c>='0' && c<='9') && !(i && c=='-'))return false;
    }
    return true;
}
struct Program {
    uint8_t data[Limit];
    size_t size;
    const char *str(unsigned pos) const { return reinterpret_cast<const char*>(data+pos); }
    const char *id() const {return str(16);}
    const char *name() const {return str(41);}
    const char *developer() const {return str(76);}
    uint32_t version() const {return word(data+12);}
    unsigned count() const {return data[10]+256u*data[11];}
    const uint8_t *at(unsigned pc) const {return data+Header+pc*5;}
    const char *literal(unsigned off) const {return str(Header+count()*5+off);}
    bool valid() const {
        if(size<Header+5+Digest || size>Limit || memcmp(data,"FPM1\2\11\1",7) ||
           (data[7]!=1 && data[7]!=3) || data[8]>3 || !data[9] || data[9]>4 ||
           !version() || version()>999999 || !field(data+16,25,true) || !field(data+41,35) ||
           !field(data+76,30) || !field(data+106,97) || memcmp(data+203,"\1\5\4\0\0",5) ||
           !count() || count()>512 || Header+count()*5+Digest>size ||
           !matchesHash(data,size-Digest,data+size-Digest))return false;
        const size_t pool=size-Digest-Header-count()*5;
        uint8_t start[64]={};
        int depth=0;
        unsigned pos=0;
        for(unsigned i=0;i<count();++i){
            if(!depth)start[i/8]|=1u<<(i%8);
            const auto *p=at(i);
            const unsigned op=*p, arg=word(p+1);
            if(op>Ticks || ((op==Load || op==Store) && arg>=32) ||
                ((op==Jump || op==JumpZero) && arg>=count()) ||
                (op==Key && !(data[7]&2)) ||
                (arg && op!=Push && op!=Load && op!=Store && op!=Jump && op!=JumpZero && op!=Text))return false;
            if(op==Text){
                if(arg!=pos || pos>=pool)return false;
                const char *s=literal(pos);
                size_t n=strnlen(s,pool-pos);
                if(n==pool-pos || n>45)return false;
                for(size_t k=0;k<n;++k)if((uint8_t)s[k]<32 || (uint8_t)s[k]==127)return false;
                pos+=n+1;
            }
            if(op==Load || op==Push || op==Key || op==Ticks)++depth;
            if(op>=Add && op<=Ge){if(depth<2)return false;--depth;}
            if(op==Store || op==JumpZero || op==Number || op==Delay)--depth;
            if(op==Rect)depth-=5;
            if(depth<0 || depth>16 || ((op==Halt || op==Jump || op==JumpZero) && depth))return false;
        }
        for(unsigned i=0;i<count();++i){
            const auto *p=at(i);
            if(*p==Jump || *p==JumpZero){
                unsigned j=word(p+1);
                if(!(start[j/8] & (1u<<(j%8))))return false;
            }
        }
        return pos==pool && *at(count()-1)==Halt;
    }
    bool read(const char *path){
        size=0;
        FILE *f=fopen(path,"rb");
        if(!f)return false;
        size=fread(data,1,Limit,f);
        bool ok=fgetc(f)==EOF && !ferror(f);
        fclose(f);
        return ok && valid();
    }
};

struct Box { uint16_t x,y,w,h,color; };
struct Machine {
    enum State { Ready, Running, Waiting, Sleeping, Done, Fault };
    State state;
    unsigned pc,sp,rows,boxes;
    uint32_t vars[32],stack[16],wake;
    char lines[8][46];
    Box shapes[8];
    const char *error;
    void fail(const char *why){state=Fault;error=why;}
    void begin(){memset(this,0,sizeof(*this));state=Running;}
    char *nextLine(){
        if(rows==8){memmove(lines,lines+1,7*sizeof(*lines));--rows;}
        return lines[rows++];
    }
    // Only call for a validated immutable Program. No execution while suspended.
    bool tick(const Program &p,uint32_t now,unsigned key){
        if(state==Waiting && !key)return false;
        if(state==Sleeping && int32_t(now-wake)<0)return false;
        if(state!=Running && state!=Waiting && state!=Sleeping)return false;
        state=Running;
        for(unsigned fuel=1024;fuel;--fuel){
            if(pc>=p.count()){fail("Invalid instruction");return true;}
            const uint8_t *ins=p.at(pc++);
            uint32_t arg=word(ins+1);
            unsigned op=ins[0];
            if(op>=Add && op<=Ge){
                const uint32_t b=stack[--sp],a=stack[sp-1];
                const int32_t x=int32_t(a),y=int32_t(b);
                if((op==Div || op==Mod) && (!b || (x==INT32_MIN && y==-1))){fail("Division error");return true;}
                switch(op){
                case Add:arg=a+b;break; case Sub:arg=a-b;break;case Mul:arg=a*b;break;
                case Div:arg=x/y;break;case Mod:arg=x%y;break;
                case Eq:arg=a==b;break;case Ne:arg=a!=b;break;
                case Lt:arg=x<y;break;case Le:arg=x<=y;break;case Gt:arg=x>y;break;case Ge:arg=x>=y;break;
                }
                stack[sp-1]=arg;continue;
            }
            switch(op){
            case Halt:state=Done;return true;
            case Push:stack[sp++]=arg;break;
            case Load:stack[sp++]=vars[arg];break;
            case Store:vars[arg]=stack[--sp];break;
            case Jump:pc=arg;break;
            case JumpZero:if(!stack[--sp])pc=arg;break;
            case Text:strcpy(nextLine(),p.literal(arg));break;
            case Number:snprintf(nextLine(),46,"%ld",long(int32_t(stack[--sp])));break;
            case Clear:rows=boxes=0;break;
            case Key:
                if(!key){--pc;state=Waiting;return true;}
                stack[sp++]=key;key=0;break;
            case Delay:
                arg=stack[--sp];
                if(arg<16 || arg>60000){fail("Delay range 16..60000 ms");return true;}
                wake=now+arg;state=Sleeping;return true;
            case Ticks:stack[sp++]=now;break;
            case Rect:{
                sp-=5;auto *v=stack+sp;
                if(boxes==8 || v[0]>=280 || v[1]>=96 || !v[2] || !v[3] ||
                   v[2]>280-v[0] || v[3]>96-v[1] || v[4]>65535){fail("Invalid rectangle");return true;}
                shapes[boxes++]={uint16_t(v[0]),uint16_t(v[1]),uint16_t(v[2]),uint16_t(v[3]),uint16_t(v[4])};
                break;
            }
            default:fail("Invalid operation");return true;
            }
        }
        fail("Step limit. Use key or delay.");return true;
    }
};
}
