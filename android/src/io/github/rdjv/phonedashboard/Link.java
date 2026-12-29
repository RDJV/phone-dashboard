package io.github.rdjv.phonedashboard;

import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothServerSocket;
import android.bluetooth.BluetoothSocket;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;
import java.io.BufferedInputStream;
import java.io.Closeable;
import java.io.IOException;
import java.io.InputStream;
import java.util.UUID;

/**
 * Waits until the computer connects. After that, the requests go over that one connection one by one.
 * Only a paired device gets in, and the connection is encrypted.
 */
final class Link {
    static final String TAG = "PhoneDashboard";
    /** The same code is on the side of the computer. */
    static final UUID SERVICE = UUID.fromString("7d1f4c52-8c0e-4b6a-9a53-2f6e0c8b71d4");
    private static final long TIMEOUT = 7000; // shorter than the 8 seconds of display.html

    /** The code that was just scanned. Its token only goes to the computer that the code came from. */
    static volatile PairCode code;

    private final Runnable connected, lost;
    private final Handler timer = new Handler(Looper.getMainLooper());
    private final Object turn = new Object(); // one request at a time
    private volatile boolean stopped;
    private volatile BluetoothServerSocket server;
    private volatile BluetoothSocket socket;
    private InputStream in; // belongs to socket; only within turn

    Link(Runnable connected, Runnable lost) {
        this.connected = connected;
        this.lost = lost;
    }

    void start() { new Thread(this::listen, "bluetooth").start(); }

    void stop() {
        stopped = true;
        close(server);
        close(socket);
    }

    private void listen() {
        while (!stopped) {
            try {
                // Can be null or give a SecurityException if Bluetooth is off or not allowed.
                BluetoothServerSocket s = BluetoothAdapter.getDefaultAdapter()
                        .listenUsingRfcommWithServiceRecord("Phone Dashboard", SERVICE);
                server = s;
                if (stopped) { close(s); return; }
                Log.i(TAG, "waiting for the computer");
                while (!stopped) use(s.accept());
            } catch (IOException | RuntimeException e) {
                if (!stopped) Log.w(TAG, "listening: " + e);
            }
            close(server);
            try { Thread.sleep(2000); } catch (InterruptedException e) { return; }
        }
    }

    /** A new connection replaces the previous one: that was from the same computer and has dropped. */
    private void use(BluetoothSocket s) throws IOException {
        close(socket);
        synchronized (turn) {
            in = new BufferedInputStream(s.getInputStream());
            socket = s;
        }
        if (stopped) { close(s); return; }
        Log.i(TAG, "connected");
        connected.run();
    }

    Http.Response request(String method, String path, boolean write) throws IOException {
        synchronized (turn) {
            final BluetoothSocket s = socket;
            if (s == null) throw new IOException("no connection");
            // A Bluetooth socket has no timeout; closing it breaks off a hanging request.
            Runnable late = () -> { Log.w(TAG, "no answer"); close(s); };
            timer.postDelayed(late, TIMEOUT);
            try {
                PairCode c = code;
                String token = c != null && c.address.equals(s.getRemoteDevice().getAddress()) ? c.token : null;
                return Http.exchange(in, s.getOutputStream(), method, path, write, token);
            } catch (IOException e) {
                Log.w(TAG, "connection lost: " + e.getMessage());
                close(s);
                socket = null;
                lost.run();
                throw e;
            } finally {
                timer.removeCallbacks(late);
            }
        }
    }

    private static void close(Closeable c) {
        if (c != null) try { c.close(); } catch (IOException e) { /* was closed already */ }
    }
}
