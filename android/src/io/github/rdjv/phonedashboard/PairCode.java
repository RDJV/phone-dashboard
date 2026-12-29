package io.github.rdjv.phonedashboard;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** What is in the QR code of the computer: its Bluetooth address and a token. pairing.go makes it. */
final class PairCode {
    private static final Pattern FORM = Pattern.compile(
            "https://github\\.com/RDJV/phone-dashboard/releases/latest#([0-9A-F]{12})-([A-Z2-7]{12})");

    final String address, token;

    private PairCode(String address, String token) {
        this.address = address;
        this.token = token;
    }

    /** Returns null if this is a different kind of code. */
    static PairCode parse(String text) {
        Matcher m = FORM.matcher(text);
        if (!m.matches()) return null;
        return new PairCode(m.group(1).replaceAll("..(?!$)", "$0:"), m.group(2));
    }
}
