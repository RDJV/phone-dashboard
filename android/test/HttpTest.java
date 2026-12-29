package io.github.rdjv.phonedashboard;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;

/** A test without extra libraries; build.sh runs it with every build. */
final class HttpTest {
    public static void main(String[] args) throws Exception {
        InputStream in = stream("HTTP/1.1 200 OK\r\nContent-Type: a/b; charset=utf-8\r\nContent-Length: 3\r\n\r\nabc"
                + "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n4\r\nWiki\r\nA;x=1\r\n0123456789\r\n0\r\n\r\n"
                + "HTTP/1.1 204 No Content\r\n\r\n"
                + "HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n");
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        Http.Response r = Http.exchange(in, out, "GET", "/d/x?window", false, null);
        check(r.status == 200 && body(r).equals("abc") && r.headers.get("content-type").equals("a/b; charset=utf-8"), "length");
        check(out.toString("UTF-8").equals("GET /d/x?window HTTP/1.1\r\nHost: localhost:8765\r\n\r\n"), "GET");
        // The next answers follow on exactly: not a byte too many or too few may have been read.
        check(body(Http.read(in)).equals("Wiki0123456789"), "chunked");
        out.reset();
        Http.version = "1.2.3";
        r = Http.exchange(in, out, "POST", "/open/1", true, "ABC");
        check(r.status == 204 && r.body.length == 0, "204");
        check(out.toString("UTF-8").contains("X-Dashboard: 1\r\nContent-Length: 0\r\n\r\n"), "POST");
        check(out.toString("UTF-8").contains("\r\nX-App-Version: 1.2.3\r\n"), "version");
        check(out.toString("UTF-8").contains("\r\nX-Pair: ABC\r\n"), "token");
        check(Http.read(in).status == 404 && in.read() == -1, "404");
        for (String bad : new String[] {"", "nonsense\r\n\r\n", "HTTP/1.1 200 OK\r\n\r\n", "HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nab",
                "HTTP/1.1 200 OK\r\nContent-Length: -1\r\n\r\n", "HTTP/1.1 200 OK\r\nContent-Length: 2000000000\r\n\r\n",
                "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nzz\r\n"}) {
            try {
                Http.read(stream(bad));
            } catch (IOException e) {
                continue;
            }
            check(false, "refused: " + bad);
        }
        System.out.println("HttpTest passed");
    }

    private static InputStream stream(String s) throws IOException { return new ByteArrayInputStream(s.getBytes("UTF-8")); }
    private static String body(Http.Response r) throws IOException { return new String(r.body, "UTF-8"); }
    private static void check(boolean ok, String what) { if (!ok) throw new AssertionError(what); }
}
