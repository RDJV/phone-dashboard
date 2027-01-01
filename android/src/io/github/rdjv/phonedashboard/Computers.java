package io.github.rdjv.phonedashboard;

import java.io.BufferedInputStream;
import java.io.Closeable;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;

/**
 * The computers that are connected, and which one is on the screen. All connections stay open, so that
 * switching is quick. Needs nothing from Android, so build.sh can test it.
 */
final class Computers {
    /** These calls come from any thread. */
    interface Listener {
        /** The computer on the screen has connected, or another one took its place. */
        void shown();
        /** The computer on the screen has dropped. */
        void lost();
        /** The list changed. */
        void listed();
    }

    /** What the button needs to know. */
    static final class State {
        int count, number; // number counts from 1; 0 = no computer on the screen
        String address, name = "", next = "";
    }

    /** The code that was just scanned. Its token only goes to the computer that the code came from. */
    static volatile PairCode code;

    static long second = 1000; // shorter in the test
    private static final int TIMEOUT = 7;  // shorter than the 8 seconds of display.html
    private static final int IDLE = 8;     // the computer hangs up after 15 seconds of silence
    private static final int RETRY = 2;    // how often to ask whether the computer knows this phone by now
    private static final int GRACE = 30;   // a computer that drops for a moment keeps its place
    private static final int NOT_LINKED = 503; // see claim in pairing.go

    private final Listener listener;
    private final ScheduledExecutorService timer = Executors.newSingleThreadScheduledExecutor(r -> {
        Thread t = new Thread(r, "timer");
        t.setDaemon(true);
        return t;
    });
    private final Map<String, Line> lines = new TreeMap<>();
    private final Map<String, Entry> list = new TreeMap<>(); // sorted, so that the numbers stay the same
    private String shown, chosen;
    private boolean stopped;

    /** chosen is the address that the user picked before, or null. */
    Computers(String chosen, Listener listener) {
        this.chosen = chosen;
        this.listener = listener;
    }

    /** A computer in the list: it is connected, or was a moment ago. */
    private static final class Entry {
        String name;
        long goneAt; // 0 = connected
    }

    /** One connection. */
    private final class Line {
        final String address, name;
        final InputStream in;
        final OutputStream out;
        final Closeable socket;
        private final Object turn = new Object(); // one request at a time
        private final Object bell = new Object();
        private long last;
        private boolean rung;
        volatile boolean linked; // the computer knows this phone

        Line(String address, String name, InputStream in, OutputStream out, Closeable socket) {
            this.address = address;
            this.name = name;
            this.in = new BufferedInputStream(in);
            this.out = out;
            this.socket = socket;
        }

        Http.Response exchange(String method, String path, boolean write, String token) throws IOException {
            synchronized (turn) {
                // A Bluetooth socket has no timeout; closing it breaks off a hanging request.
                ScheduledFuture<?> late;
                try {
                    late = timer.schedule(() -> close(socket), TIMEOUT * second, TimeUnit.MILLISECONDS);
                } catch (RejectedExecutionException e) {
                    throw new IOException("stopped");
                }
                try {
                    return Http.exchange(in, out, method, path, write, token);
                } catch (IOException e) {
                    drop(this);
                    throw e;
                } finally {
                    late.cancel(false);
                    synchronized (bell) { last = now(); }
                }
            }
        }

        /** Asks for something small when the page is silent. Until the computer knows this phone, it only says 503. */
        void keep() {
            try {
                while (true) {
                    PairCode c = code;
                    String token = c != null && c.address.equals(address) ? c.token : null;
                    if (exchange("GET", "/ping", false, token).status != NOT_LINKED && !linked) {
                        linked = true;
                        enlist(this);
                    }
                    synchronized (bell) {
                        long wait;
                        while (!rung && (wait = last + (linked ? IDLE : RETRY) * second - now()) > 0) bell.wait(wait);
                        rung = false;
                    }
                }
            } catch (IOException | RuntimeException | InterruptedException e) {
                drop(this);
            }
        }

        void ring() {
            synchronized (bell) {
                rung = true;
                bell.notifyAll();
            }
        }
    }

    /** A new connection replaces the previous one of the same computer: that one has dropped. */
    void add(String address, String name, InputStream in, OutputStream out, Closeable socket) {
        Line l = new Line(address, name, in, out, socket), old;
        synchronized (this) { old = lines.get(address); }
        if (old != null) drop(old);
        boolean late;
        synchronized (this) {
            late = stopped;
            if (!late) lines.put(address, l);
        }
        if (late) close(socket);
        else new Thread(l::keep, "computer").start();
    }

    private void enlist(Line l) {
        boolean show;
        synchronized (this) {
            if (lines.get(l.address) != l) return;
            Entry e = new Entry();
            e.name = l.name;
            list.put(l.address, e);
            show = shown == null || l.address.equals(shown) || l.address.equals(chosen);
            if (show) shown = l.address;
        }
        listener.listed();
        if (show) listener.shown();
    }

    private void drop(Line l) {
        close(l.socket);
        boolean lost;
        synchronized (this) {
            if (lines.get(l.address) != l) return; // replaced or dropped already
            lines.remove(l.address);
            gone(l.address);
            lost = l.linked && l.address.equals(shown);
        }
        if (lost) listener.lost();
    }

    private void gone(String address) {
        Entry e = list.get(address);
        if (e == null || e.goneAt != 0) return;
        e.goneAt = now();
        timer.schedule(this::clean, GRACE * second + 1, TimeUnit.MILLISECONDS);
    }

    /** Forgets the computers that stay away. If the one on the screen is among them, another one takes its place. */
    private void clean() {
        boolean other = false;
        synchronized (this) {
            if (stopped) return;
            for (Iterator<Entry> i = list.values().iterator(); i.hasNext(); ) {
                Entry e = i.next();
                if (e.goneAt != 0 && now() - e.goneAt >= GRACE * second) i.remove();
            }
            if (shown != null && !list.containsKey(shown)) {
                List<String> left = connected();
                shown = left.isEmpty() ? null : left.get(0);
                other = shown != null;
            }
        }
        listener.listed();
        if (other) listener.shown();
    }

    private List<String> connected() {
        List<String> out = new ArrayList<>();
        for (Map.Entry<String, Entry> e : list.entrySet()) if (e.getValue().goneAt == 0) out.add(e.getKey());
        return out;
    }

    /** The connected computer after the one on the screen, or null if there is no other. */
    private String after() {
        String first = null;
        for (String a : connected()) {
            if (a.equals(shown)) continue;
            if (shown != null && a.compareTo(shown) > 0) return a;
            if (first == null) first = a;
        }
        return first;
    }

    /** Puts the next computer on the screen and returns its address, or null if there is no other. */
    String next() {
        String a;
        synchronized (this) { a = after(); }
        if (a != null) choose(a);
        return a;
    }

    /** From now on this computer goes first, also if it connects later. */
    void choose(String address) {
        boolean show;
        synchronized (this) {
            chosen = address;
            show = connected().contains(address) && !address.equals(shown);
            if (show) shown = address;
        }
        if (show) listener.shown();
    }

    /** A code was scanned: sends its token at once if that computer is connected already. */
    void scanned(String address) {
        choose(address);
        Line l;
        synchronized (this) { l = lines.get(address); }
        if (l != null) l.ring();
    }

    synchronized State state() {
        State s = new State();
        s.address = shown;
        s.count = list.size();
        int n = 0;
        for (Map.Entry<String, Entry> e : list.entrySet()) {
            n++;
            if (!e.getKey().equals(shown)) continue;
            s.number = n;
            s.name = e.getValue().name;
        }
        String a = after();
        if (a != null) s.next = list.get(a).name;
        return s;
    }

    /** Asks the computer on the screen. */
    Http.Response request(String method, String path, boolean write) throws IOException {
        Line l;
        synchronized (this) { l = shown == null ? null : lines.get(shown); }
        if (l == null || !l.linked) throw new IOException("no connection");
        return l.exchange(method, path, write, null);
    }

    void stop() {
        List<Line> all;
        synchronized (this) {
            stopped = true;
            all = new ArrayList<>(lines.values());
            lines.clear(); // so that nobody hears about these
        }
        for (Line l : all) close(l.socket);
        timer.shutdown();
    }

    private static long now() { return System.nanoTime() / 1_000_000; }

    static void close(Closeable c) {
        if (c != null) try { c.close(); } catch (IOException e) { /* was closed already */ }
    }
}
