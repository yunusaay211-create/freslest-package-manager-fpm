using Freslest;

public class App {
    public static void Main() {
        int n = 0;
        int key = 0;
        while (1 == 1) {
            UI.Clear();
            UI.Print("Counter / OK +1, DOWN -1");
            UI.Number(n);
            UI.Rect(0, 38, 160, 4, 2047);
            key = UI.Key();
            if (key == 1) {
                n += 1;
            }
            if (key == 3) {
                n -= 1;
            }
        }
    }
}
