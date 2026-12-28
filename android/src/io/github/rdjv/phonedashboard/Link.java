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
 * Wacht tot de computer verbindt. Daarna gaan de verzoeken een voor een over die ene verbinding.
 * Alleen een gekoppeld apparaat komt erin, en de verbinding is versleuteld.
 */
final class Link {
    static final String TAG = "PhoneDashboard";
    /** Dezelfde code staat aan de kant van de computer. */
    static final UUID SERVICE = UUID.fromString("7d1f4c52-8c0e-4b6a-9a53-2f6e0c8b71d4");
    private static final long TIMEOUT = 7000; // korter dan de 8 seconden van display.html

    private final Runnable connected, lost;
    private final Handler timer = new Handler(Looper.getMainLooper());
    private final Object turn = new Object(); // een verzoek tegelijk
    private volatile boolean stopped;
    private volatile BluetoothServerSocket server;
    private volatile BluetoothSocket socket;
    private InputStream in; // hoort bij socket; alleen binnen turn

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
                // Kan null zijn of een SecurityException geven als Bluetooth uit staat of niet mag.
                BluetoothServerSocket s = BluetoothAdapter.getDefaultAdapter()
                        .listenUsingRfcommWithServiceRecord("Phone Dashboard", SERVICE);
                server = s;
                if (stopped) { close(s); return; }
                Log.i(TAG, "wacht op de computer");
                while (!stopped) use(s.accept());
            } catch (IOException | RuntimeException e) {
                if (!stopped) Log.w(TAG, "luisteren: " + e);
            }
            close(server);
            try { Thread.sleep(2000); } catch (InterruptedException e) { return; }
        }
    }

    /** Een nieuwe verbinding vervangt de vorige: die is dan van dezelfde computer en weggevallen. */
    private void use(BluetoothSocket s) throws IOException {
        close(socket);
        synchronized (turn) {
            in = new BufferedInputStream(s.getInputStream());
            socket = s;
        }
        if (stopped) { close(s); return; }
        Log.i(TAG, "verbonden");
        connected.run();
    }

    Http.Response request(String method, String path, boolean write) throws IOException {
        synchronized (turn) {
            final BluetoothSocket s = socket;
            if (s == null) throw new IOException("geen verbinding");
            // Een Bluetooth-socket kent geen time-out; sluiten breekt een hangend verzoek af.
            Runnable late = () -> { Log.w(TAG, "geen antwoord"); close(s); };
            timer.postDelayed(late, TIMEOUT);
            try {
                return Http.exchange(in, s.getOutputStream(), method, path, write);
            } catch (IOException e) {
                Log.w(TAG, "verbinding weg: " + e.getMessage());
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
        if (c != null) try { c.close(); } catch (IOException e) { /* was al dicht */ }
    }
}
