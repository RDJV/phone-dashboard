package io.github.rdjv.phonedashboard;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.util.concurrent.atomic.AtomicInteger;

/** Lets computers connect, drop and come back, with network sockets in place of Bluetooth. */
final class ComputersTest {
    private static final AtomicInteger shown = new AtomicInteger(), lost = new AtomicInteger();

    public static void main(String[] args) throws Exception {
        Computers.second = 50;
        Computers c = computers(null);
        check(c.state().count == 0 && c.next() == null, "empty");
        refused(c);

        Fake a = new Fake("A", 404), b = new Fake("B", 404);
        b.connect(c);
        until(() -> "B".equals(c.state().address), "the first one is shown");
        a.connect(c);
        until(() -> c.state().count == 2, "two computers");
        Computers.State s = c.state();
        check(s.address.equals("B") && s.number == 2 && s.name.equals("name B") && s.next.equals("name A"), "the second one waits");
        check(ask(c).equals("B"), "answer of B");
        check(c.next().equals("A") && c.state().number == 1 && ask(c).equals("A"), "switched");
        check(shown.get() == 2 && lost.get() == 0, "events " + shown + " " + lost);

        // Both stay connected, also the one that is not on the screen. Each gets a sign of life.
        int pings = b.pings.get();
        Thread.sleep(20 * Computers.second);
        check(b.pings.get() > pings && !b.socket.isClosed() && c.state().count == 2 && shown.get() == 2, "kept open");

        // A short break changes nothing: the chosen computer keeps its place.
        a.socket.close();
        until(() -> lost.get() == 1, "lost");
        refused(c);
        check(c.state().address.equals("A") && c.state().count == 2, "keeps its place");
        a.connect(c);
        until(() -> shown.get() == 3, "back");
        check(ask(c).equals("A"), "answer after the break");

        // If it stays away the other one takes over, until it returns.
        a.socket.close();
        until(() -> "B".equals(c.state().address), "B takes over");
        check(c.state().count == 1 && ask(c).equals("B"), "only B left");
        a.connect(c);
        until(() -> "A".equals(c.state().address), "the chosen one returns");

        // A new connection of the same computer replaces the old one.
        Socket before = a.socket;
        a.connect(c);
        until(() -> before.isClosed(), "old connection closed");
        until(() -> c.state().count == 2 && works(c), "new connection works");

        // A computer that stops answering is dropped.
        a.silent = true;
        refused(c);
        a.silent = false;
        c.stop();
        until(() -> b.ended, "stop hangs up");
        refused(c);

        // A computer that does not know this phone stays out of the list until the code was scanned.
        Computers d = computers(null);
        Fake x = new Fake("X", 503);
        a.connect(d);
        x.connect(d);
        until(() -> x.pings.get() > 1, "asks again");
        check(d.state().count == 1 && x.token == null, "not in the list");
        Computers.code = PairCode.parse("https://github.com/RDJV/phone-dashboard/releases/latest#00000000000A-ABCDEFGHIJKL");
        x.address = Computers.code.address;
        x.connect(d);
        until(() -> x.token != null, "token sent");
        check(x.token.equals("ABCDEFGHIJKL") && a.token == null, "only to the computer of the code");
        d.scanned(x.address);
        x.status = 404;
        x.connect(d);
        until(() -> x.address.equals(d.state().address), "goes first after scanning");
        d.stop();

        // The choice of last time goes first, also if it connects later.
        Computers e = computers("B");
        a.connect(e);
        until(() -> "A".equals(e.state().address), "A is there first");
        b.connect(e);
        until(() -> "B".equals(e.state().address), "B was chosen");
        e.stop();
        System.out.println("ComputersTest passed");
    }

    private static Computers computers(String chosen) {
        return new Computers(chosen, new Computers.Listener() {
            @Override public void shown() { shown.incrementAndGet(); }
            @Override public void lost() { lost.incrementAndGet(); }
            @Override public void listed() { }
        });
    }

    /** A computer that answers every request with its address. */
    private static final class Fake {
        final AtomicInteger pings = new AtomicInteger();
        volatile String address, token;
        volatile int status;
        volatile boolean silent, ended;
        volatile Socket socket; // the side of the phone

        Fake(String address, int status) {
            this.address = address;
            this.status = status;
        }

        void connect(Computers c) throws IOException {
            try (ServerSocket s = new ServerSocket(0, 1, InetAddress.getLoopbackAddress())) {
                socket = new Socket(s.getInetAddress(), s.getLocalPort());
                Socket mine = s.accept();
                Thread t = new Thread(() -> serve(mine));
                t.setDaemon(true);
                t.start();
            }
            c.add(address, "name " + address, socket.getInputStream(), socket.getOutputStream(), socket);
        }

        private void serve(Socket s) {
            try (Socket closing = s) {
                BufferedReader in = new BufferedReader(new InputStreamReader(s.getInputStream(), "UTF-8"));
                for (String first; (first = in.readLine()) != null; ) {
                    for (String l; !(l = in.readLine()).isEmpty(); ) if (l.startsWith("X-Pair: ")) token = l.substring(8);
                    boolean ping = first.startsWith("GET /ping ");
                    if (ping) pings.incrementAndGet();
                    if (silent) continue;
                    s.getOutputStream().write(("HTTP/1.1 " + (ping ? status : 200) + " -\r\nContent-Length: " + address.length()
                            + "\r\n\r\n" + address).getBytes("UTF-8"));
                }
            } catch (IOException | RuntimeException e) { /* hung up */ }
            ended = true;
        }
    }

    private static String ask(Computers c) throws IOException { return new String(c.request("GET", "/stats/x", false).body, "UTF-8"); }

    private static boolean works(Computers c) {
        try {
            return ask(c).equals("A");
        } catch (IOException e) {
            return false;
        }
    }

    private static void refused(Computers c) {
        try {
            c.request("GET", "/", false);
        } catch (IOException e) {
            return;
        }
        check(false, "should have been refused");
    }

    private interface Test { boolean ok() throws Exception; }

    private static void until(Test t, String what) throws Exception {
        for (long end = System.nanoTime() + 10_000_000_000L; !t.ok(); Thread.sleep(5)) check(System.nanoTime() < end, what);
    }

    private static void check(boolean ok, String what) {
        if (!ok) throw new AssertionError(what);
    }
}
