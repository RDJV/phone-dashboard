package io.github.rdjv.phonedashboard;

import com.google.zxing.BarcodeFormat;
import com.google.zxing.common.BitMatrix;
import com.google.zxing.qrcode.QRCodeWriter;

/** Reads a code as the camera sees it: turned, small in the picture and with little contrast. */
final class QrTest {
    private static final String TEXT = "https://github.com/RDJV/phone-dashboard/releases/latest#C0FFEE0000AA-ABCDEFGH2345";

    public static void main(String[] args) throws Exception {
        PairCode c = PairCode.parse(TEXT);
        check(c != null && c.address.equals("C0:FF:EE:00:00:AA") && c.token.equals("ABCDEFGH2345"), "parse");
        for (String bad : new String[] {"", "https://example.com", TEXT + "6", " " + TEXT, TEXT.replace("RDJV", "rdjv"),
                TEXT.replace("AA-", "GG-"), TEXT.substring(0, TEXT.length() - 1)}) {
            check(PairCode.parse(bad) == null, "refused: " + bad);
        }
        BitMatrix m = new QRCodeWriter().encode(TEXT, BarcodeFormat.QR_CODE, 1, 1);
        for (int angle : new int[] {0, 7, 90, 180, 200, 270}) {
            check(TEXT.equals(QrReader.read(photo(m, 1280, 720, 9, Math.toRadians(angle)), 1280, 720)), "turned " + angle);
        }
        check(TEXT.equals(QrReader.read(photo(m, 640, 480, 4, 0.1), 640, 480)), "small");
        check(QrReader.read(new byte[640 * 480 * 3 / 2], 640, 480) == null, "empty picture");
        System.out.println("QrTest passed");
    }

    /** A picture like that of the camera (NV21), with size pixels per block. */
    private static byte[] photo(BitMatrix m, int w, int h, double size, double angle) {
        byte[] p = new byte[w * h * 3 / 2];
        double sin = Math.sin(angle), cos = Math.cos(angle);
        for (int y = 0; y < h; y++) {
            for (int x = 0; x < w; x++) {
                double dx = (x - w / 2.0) / size, dy = (y - h / 2.0) / size;
                int mx = (int) Math.floor(dx * cos + dy * sin + m.getWidth() / 2.0);
                int my = (int) Math.floor(dy * cos - dx * sin + m.getHeight() / 2.0);
                boolean inside = mx >= 0 && my >= 0 && mx < m.getWidth() && my < m.getHeight();
                p[y * w + x] = (byte) (inside ? m.get(mx, my) ? 70 : 170 : 120);
            }
        }
        return p;
    }

    private static void check(boolean ok, String what) { if (!ok) throw new AssertionError(what); }
}
