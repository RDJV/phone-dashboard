package io.github.rdjv.phonedashboard;

import java.io.ByteArrayOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;

/** Het kleine deel van HTTP/1.1 dat nodig is om via een open verbinding met de computer te praten. */
final class Http {
    private static final int MAX = 4 << 20;

    static final class Response {
        int status;
        String reason = "";
        final Map<String, String> headers = new LinkedHashMap<>(); // namen in kleine letters
        byte[] body = new byte[0];
    }

    /** Gaat mee met elk verzoek, zodat het programma op de computer ziet of de app verouderd is. */
    static volatile String version = "";

    private Http() {}

    static Response exchange(InputStream in, OutputStream out, String method, String path, boolean write) throws IOException {
        String head = method + " " + path + " HTTP/1.1\r\nHost: localhost:8765\r\n"
                + (version.isEmpty() ? "" : "X-App-Version: " + version + "\r\n")
                + (write ? "X-Dashboard: 1\r\n" : "")
                + (method.equals("GET") ? "" : "Content-Length: 0\r\n") + "\r\n";
        out.write(head.getBytes("UTF-8"));
        out.flush();
        return read(in);
    }

    static Response read(InputStream in) throws IOException {
        Response r = new Response();
        String[] first = line(in).split(" ", 3);
        if (first.length < 2 || !first[0].startsWith("HTTP/1.")) throw new IOException("geen HTTP-antwoord");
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
            while (!line(in).isEmpty()) { /* eventuele nakomende headers */ }
        } else {
            String n = r.headers.get("content-length");
            if (n == null) throw new IOException("antwoord zonder lengte");
            copy(in, body, number(n, 10));
        }
        r.body = body.toByteArray();
        return r;
    }

    private static int number(String s, int radix) throws IOException {
        try {
            int n = Integer.parseInt(s, radix);
            if (n >= 0) return n;
        } catch (NumberFormatException e) { /* hieronder */ }
        throw new IOException("ongeldig getal: " + s);
    }

    private static void copy(InputStream in, ByteArrayOutputStream out, int n) throws IOException {
        if (n > MAX - out.size()) throw new IOException("antwoord te groot");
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
            if (b.size() > 8192) throw new IOException("regel te lang");
            if (c != '\r') b.write(c);
        }
        return b.toString("UTF-8");
    }
}
