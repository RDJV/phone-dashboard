package io.github.rdjv.phonedashboard;

import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothDevice;
import android.bluetooth.BluetoothServerSocket;
import android.bluetooth.BluetoothSocket;
import android.util.Log;
import java.io.IOException;
import java.util.UUID;

/**
 * Waits until a computer connects. Computers keeps the connections and sends the requests.
 * Only a paired device gets in, and the connection is encrypted.
 */
final class Link {
    static final String TAG = "PhoneDashboard";
    /** The same code is on the side of the computer. */
    static final UUID SERVICE = UUID.fromString("7d1f4c52-8c0e-4b6a-9a53-2f6e0c8b71d4");

    final Computers computers;
    private volatile boolean stopped;
    private volatile BluetoothServerSocket server;

    Link(Computers computers) { this.computers = computers; }

    void start() { new Thread(this::listen, "bluetooth").start(); }

    void stop() {
        stopped = true;
        Computers.close(server);
        computers.stop();
    }

    private void listen() {
        while (!stopped) {
            try {
                // Can be null or give a SecurityException if Bluetooth is off or not allowed.
                BluetoothServerSocket s = BluetoothAdapter.getDefaultAdapter()
                        .listenUsingRfcommWithServiceRecord("Phone Dashboard", SERVICE);
                server = s;
                if (stopped) { Computers.close(s); return; }
                Log.i(TAG, "waiting for a computer");
                while (!stopped) use(s.accept());
            } catch (IOException | RuntimeException e) {
                if (!stopped) Log.w(TAG, "listening: " + e);
            }
            Computers.close(server);
            try { Thread.sleep(2000); } catch (InterruptedException e) { return; }
        }
    }

    private void use(BluetoothSocket s) {
        try {
            BluetoothDevice d = s.getRemoteDevice();
            String name = d.getName(); // null if Android does not know it
            Log.i(TAG, "connected");
            computers.add(d.getAddress(), name == null ? d.getAddress() : name, s.getInputStream(), s.getOutputStream(), s);
        } catch (IOException | RuntimeException e) { // the other computers stay connected
            Log.w(TAG, "connection: " + e);
            Computers.close(s);
        }
    }
}
