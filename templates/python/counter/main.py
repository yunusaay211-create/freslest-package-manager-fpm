import freslest

def main():
    n = 0
    key = 0
    while True:
        freslest.clear()
        freslest.print("Counter / OK +1, DOWN -1")
        freslest.number(n)
        freslest.rect(0, 38, 160, 4, 2047)
        key = freslest.key()
        if key == 1:
            n += 1
        if key == 3:
            n -= 1
