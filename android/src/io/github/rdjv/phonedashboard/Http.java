package io.github.rdjv.phonedashboard;

import java.io.ByteArrayOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;

/** The small part of HTTP/1.1 that is needed to talk to the computer over an open connection. */
final class Http {
    private static final int MAX = 4 << 20;

    static final class Response {
        int status;
        String reason = "";
        final Map<String, String> headers = new LinkedHashMap<>(); // names in lower case
        byte[] body = new byte[0];
    }

    /** Goes along with every request, so that the program on the computer sees whether the app is outdated. */
    static volatile String version = "";

    private Http() {}

    /** The token is that of a scanned code, or null. */
    static Response exchange(InputStream in, OutputStream out, String method, String path, boolean write, String token) throws IOException {
        String head = method + " " + path + " HTTP/1.1\r\nHost: localhost:8765\r\n"
                + (version.isEmpty() ? "" : "X-App-Version: " + version + "\r\n")
                + (token == null ? "" : "X-Pair: " + token + "\r\n")
                + (write ? "X-Dashboard: 1\r\n" : "")
                + (method.equals("GET") ? "" : "Content-Length: 0\r\n") + "\r\n";
        out.write(head.getBytes("UTF-8"));
        out.flush();
        return read(in);
    }

    static Response read(InputStream in) throws IOException {
        Response r = new Response();
        String[] first = line(in).split(" ", 3);
        if (first.length < 2 || !first[0].startsWith("HTTP/1.")) throw new IOException("no HTTP answer");
        r.status = number(first[1], 10);
        if (first.length > 2) r.reason = first[2];
        for (String l; !(l = line(in)).isEmpty(); ) {
            int i = l.indexOf(':');
            if (i > 0) r.headers.put(l.substring(0, i).toLowerCase(Locale.ROOT), l.substring(i + 1).trim());
        }
        if (r.status == 204 || r.status == 304) return r;
        ByteArrayOutputStream body = new ByteArrayOutputStream();
        if ("chunked".equalsIgnoreCase(r.headers.get("transfer-encoding"))) {
            for (int n; (n = number(line(in).split(";", 2)[0].trim(), 16)) > 0; ) {
                copy(in, body, n);
                line(in);
            }
            while (!line(in).isEmpty()) { /* possible trailing headers */ }
        } else {
            String n = r.headers.get("content-length");
            if (n == null) throw new IOException("answer without length");
            copy(in, body, number(n, 10));
        }
        r.body = body.toByteArray();
        return r;
    }

    private static int number(String s, int radix) throws IOException {
        try {
            int n = Integer.parseInt(s, radix);
            if (n >= 0) return n;
        } catch (NumberFormatException e) { /* below */ }
        throw new IOException("invalid number: " + s);
    }

    private static void copy(InputStream in, ByteArrayOutputStream out, int n) throws IOException {
        if (n > MAX - out.size()) throw new IOException("answer too large");
        byte[] b = new byte[Math.min(8192, Math.max(n, 1))];
        while (n > 0) {
            int k = in.read(b, 0, Math.min(b.length, n));
            if (k < 0) throw new EOFException();
            out.write(b, 0, k);
            n -= k;
        }
    }

    private static String line(InputStream in) throws IOException {
        ByteArrayOutputStream b = new ByteArrayOutputStream();
        for (int c; (c = in.read()) != '\n'; ) {
            if (c < 0) throw new EOFException();
            if (b.size() > 8192) throw new IOException("line too long");
            if (c != '\r') b.write(c);
        }
        return b.toString("UTF-8");
    }
}
