// Execute the same interpreter used by the board, without graphics or flash.
#include "fpm_vm.h"
#include <cassert>
int main(int argc,char **argv){
    assert(argc>1);
    for(int i=1;i<argc;++i){
        fpm::Program app{};
        assert(app.read(argv[i]));
        fpm::Machine vm{};
        for(unsigned attempt=0;attempt<12;++attempt){
            vm.begin();assert(vm.tick(app,10,0));
            if(app.data[7]==1){
                assert(vm.state==fpm::Machine::Done && vm.rows==1 && !strcmp(vm.lines[0],"Merhaba Freslest!"));
            }else{
                assert(vm.state==fpm::Machine::Waiting && vm.rows==2 && !strcmp(vm.lines[1],"0"));
                assert(vm.tick(app,11,1) && !strcmp(vm.lines[1],"1"));
                assert(vm.tick(app,12,1) && !strcmp(vm.lines[1],"2"));
                assert(vm.tick(app,13,3) && !strcmp(vm.lines[1],"1"));
                assert(vm.boxes==1 && vm.shapes[0].w==160 && vm.shapes[0].color==2047);
            }
        }
        for(size_t j=0;j<app.size;j++){app.data[j]^=1;assert(!app.valid());app.data[j]^=1;}
        for(size_t n=0,sz=app.size;n<sz;n++){app.size=n;assert(!app.valid());}
        printf("PASS %s, 12 launches, edits and truncations rejected\n",argv[i]);
    }
    printf("Program %zu, VM %zu host bytes\n",sizeof(fpm::Program),sizeof(fpm::Machine));
}
