package io.github.rdjv.phonedashboard;

import android.Manifest;
import android.app.Activity;
import android.bluetooth.BluetoothAdapter;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.util.Log;
import android.view.View;
import android.view.WindowManager;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.util.Collections;

/** Toont het dashboard van de computer schermvullend. Alle gegevens komen via Link binnen. */
public final class MainActivity extends Activity {
    // De computer vult zelf in welk toestel dit is. Met ?venster probeert de pagina niet zelf
    // naar volledig scherm te gaan, want dat is de app al.
    private static final String PAGE = "http://localhost/d/bluetooth?venster";

    private WebView web;
    private Link link;
    private boolean loaded;

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        web = new WebView(this);
        web.setBackgroundColor(Color.BLACK);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.getSettings().setAllowContentAccess(false);
        web.setWebViewClient(new Client());
        setContentView(web);
        waiting();
        if (Build.VERSION.SDK_INT >= 31
                && checkSelfPermission(Manifest.permission.BLUETOOTH_CONNECT) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[] {Manifest.permission.BLUETOOTH_CONNECT}, 1);
        } else {
            enableBluetooth();
        }
    }

    @Override public void onRequestPermissionsResult(int code, String[] names, int[] results) {
        if (results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED) enableBluetooth();
    }

    private void enableBluetooth() {
        BluetoothAdapter a = BluetoothAdapter.getDefaultAdapter();
        if (a != null && !a.isEnabled()) startActivityForResult(new Intent(BluetoothAdapter.ACTION_REQUEST_ENABLE), 2);
    }

    private void waiting() {
        web.loadDataWithBaseURL(null, "<body style='background:#000;color:#9fb0aa;font:20px sans-serif;text-align:center;padding-top:40vh'>"
                + "Waiting for the computer&hellip;", "text/html", "utf-8", null);
    }

    @Override protected void onStart() {
        super.onStart();
        link = new Link(() -> runOnUiThread(() -> {
            if (!loaded) web.loadUrl(PAGE);
        }));
        link.start();
        web.onResume();
    }

    @Override protected void onStop() {
        web.onPause();
        link.stop();
        super.onStop();
    }

    @Override protected void onDestroy() {
        web.destroy();
        super.onDestroy();
    }

    @SuppressWarnings("deprecation") // de opvolger bestaat pas vanaf Android 11
    @Override public void onWindowFocusChanged(boolean focus) {
        super.onWindowFocusChanged(focus);
        if (focus) web.setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY | View.SYSTEM_UI_FLAG_FULLSCREEN
                | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
    }

    private final class Client extends WebViewClient {
        @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest q) {
            Uri u = q.getUrl();
            if (!"http".equals(u.getScheme())) return null;
            Http.Response r;
            try {
                if (!"localhost".equals(u.getHost())) throw new IOException("onbekend adres");
                String path = u.getEncodedPath() + (u.getEncodedQuery() == null ? "" : "?" + u.getEncodedQuery());
                boolean write = q.getRequestHeaders().containsKey("X-Dashboard");
                r = link.request(q.getMethod(), path, write);
            } catch (IOException e) {
                r = new Http.Response();
                r.status = 503;
            }
            if (q.isForMainFrame()) {
                boolean ok = r.status == 200;
                Log.i(Link.TAG, "pagina: " + r.status);
                runOnUiThread(() -> {
                    loaded = ok;
                    if (!ok) waiting();
                });
            }
            String type = r.headers.get("content-type");
            String mime = type == null ? "text/plain" : type.split(";")[0].trim();
            return new WebResourceResponse(mime, "utf-8", r.status, r.reason.isEmpty() ? "-" : r.reason,
                    Collections.singletonMap("Cache-Control", "no-store"), new ByteArrayInputStream(r.body));
        }

        @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest q) { return true; }
    }
}
