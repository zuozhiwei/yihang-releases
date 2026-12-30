public class Main {
    static long fee(int days) {
        return Math.max(days - 7, 0) * 2L;
    }

    public static void main(String[] args) {
        if (args.length != 1) {
            System.out.println("运行示例 java Main 8");
            return;
        }
        try {
            int days = Integer.parseInt(args[0]);
            if (days < 0) {
                System.out.println("天数不能小于 0");
                return;
            }
            System.out.println(fee(days));
        } catch (NumberFormatException e) {
            System.out.println("请输入整数");
        }
    }
}
