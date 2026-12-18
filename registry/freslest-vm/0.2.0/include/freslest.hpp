#pragma once
namespace Freslest {
void print(const char *text);
void print(int value);
void number(int value);
void clear();
void rect(int x,int y,int width,int height,int rgb565);
int key();
int ticks();
void delay(int ms);
}
