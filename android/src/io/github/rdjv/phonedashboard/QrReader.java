package io.github.rdjv.phonedashboard;

import com.google.zxing.BinaryBitmap;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.ReaderException;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;

/** Finds a QR code in a picture of the camera. It works in any direction, so nothing has to be rotated. */
final class QrReader {
    private QrReader() {}

    /** The picture starts with one byte of brightness per pixel. Returns null if there is no readable code. */
    static String read(byte[] picture, int width, int height) {
        try {
            return new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(
                    new PlanarYUVLuminanceSource(picture, width, height, 0, 0, width, height, false)))).getText();
        } catch (ReaderException e) {
            return null;
        }
    }
}
