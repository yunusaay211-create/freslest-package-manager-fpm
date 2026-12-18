import freslest

def main():
    seconds = 5
    while seconds > 0:
        freslest.clear()
        freslest.print("Time remaining")
        freslest.number(seconds)
        freslest.rect(0, 46, seconds * 48, 8, 2047)
        freslest.delay(1000)
        seconds -= 1
    freslest.clear()
    freslest.print("Done!")
