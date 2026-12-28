package io.github.rdjv.phonedashboard;

import android.Manifest;
import android.app.Activity;
import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothClass;
import android.bluetooth.BluetoothDevice;
import android.content.ActivityNotFoundException;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.SystemClock;
import android.provider.Settings;
import android.util.Log;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.util.Collections;

/**
 * Toont het dashboard van de computer schermvullend. Alle gegevens komen via Link binnen. Zolang er
 * nog geen dashboard is, legt een eigen scherm uit wat er moet gebeuren.
 */
public final class MainActivity extends Activity {
    // De computer vult zelf in welk toestel dit is. Met ?venster probeert de pagina niet zelf
    // naar volledig scherm te gaan, want dat is de app al.
    private static final String PAGE = "http://localhost/d/bluetooth?venster";
    private static final String DOWNLOAD = "github.com/RDJV/phone-dashboard";
    private static final String PRIVACY = "https://github.com/RDJV/phone-dashboard/blob/main/PRIVACY.md";
    private static final long RELOAD_AFTER = 30_000; // de computer kan intussen een nieuwere pagina hebben
    private static final long SLEEP_AFTER = 10 * 60_000; // zonder computer mag het scherm uit

    private FrameLayout root;
    private WebView web;
    private View panel, bar;
    private TextView title, text;
    private Button button;
    private Link link;
    private boolean loaded, refused;
    private volatile Demo demo; // null = het echte dashboard
    private long lostAt; // 0 = verbonden of nog nooit verbonden geweest
    private final Runnable sleep = () -> getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);

    private final BroadcastReceiver changes = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) { refresh(); }
    };

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        try {
            Http.version = getPackageManager().getPackageInfo(getPackageName(), 0).versionName;
        } catch (android.content.pm.PackageManager.NameNotFoundException e) { /* dit is de app zelf */ }
        root = new FrameLayout(this);
        root.setBackgroundColor(Color.BLACK);
        web = new WebView(this);
        web.setBackgroundColor(Color.BLACK);
        web.setVerticalScrollBarEnabled(false);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.getSettings().setAllowContentAccess(false);
        web.setWebViewClient(new Client());
        root.addView(web);
        root.addView(bar = bar(), new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(48), Gravity.BOTTOM));
        root.addView(panel = panel());
        if (Build.VERSION.SDK_INT >= 28) {
            // Vanaf Android 15 loopt een app altijd door achter de camera in het scherm.
            root.setOnApplyWindowInsetsListener((v, i) -> {
                if (i.getDisplayCutout() == null) v.setPadding(0, 0, 0, 0);
                else v.setPadding(i.getDisplayCutout().getSafeInsetLeft(), i.getDisplayCutout().getSafeInsetTop(),
                        i.getDisplayCutout().getSafeInsetRight(), i.getDisplayCutout().getSafeInsetBottom());
                return i;
            });
        }
        setContentView(root);
    }

    private View panel() {
        LinearLayout l = new LinearLayout(this);
        l.setOrientation(LinearLayout.VERTICAL);
        l.setGravity(Gravity.CENTER);
        l.setPadding(dp(24), dp(24), dp(24), dp(24));
        ImageView logo = new ImageView(this);
        logo.setImageResource(R.drawable.logo);
        l.addView(logo, new LinearLayout.LayoutParams(dp(72), dp(72)));
        title = label(24, 0xffe8ecea);
        text = label(17, 0xff9fb0aa);
        text.setMaxWidth(dp(460));
        l.addView(title);
        l.addView(text);
        button = new Button(this);
        button.setAllCaps(false);
        button.setTextSize(17);
        button.setPadding(dp(24), 0, dp(24), 0);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        p.topMargin = dp(24);
        l.addView(button, p);
        // Wie de app los installeert, weet nog niet dat er ook een programma op de computer nodig is.
        TextView note = label(15, 0xff9fb0aa);
        note.setMaxWidth(dp(460));
        note.setText(getString(R.string.program_note) + "\n" + DOWNLOAD);
        l.addView(note);
        Button example = new Button(this, null, android.R.attr.borderlessButtonStyle);
        example.setAllCaps(false);
        example.setTextSize(16);
        example.setText(R.string.demo_button);
        example.setTextColor(0xff5fe0b0);
        example.setOnClickListener(v -> showDemo(true));
        l.addView(example, new LinearLayout.LayoutParams(p));
        Button privacy = new Button(this, null, android.R.attr.borderlessButtonStyle);
        privacy.setAllCaps(false);
        privacy.setText(R.string.privacy);
        privacy.setTextColor(0xff9fb0aa);
        privacy.setOnClickListener(v -> {
            try {
                startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(PRIVACY)));
            } catch (ActivityNotFoundException e) {
                privacy.setText(PRIVACY); // geen browser
            }
        });
        l.addView(privacy, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        ScrollView s = new ScrollView(this); // op een klein scherm met grote letters past het niet altijd
        s.setFillViewport(true);
        s.setBackgroundColor(Color.BLACK);
        s.addView(l);
        return s;
    }

    /** Staat onder het voorbeeld, zodat niemand de cijfers voor echt aanziet. */
    private View bar() {
        LinearLayout l = new LinearLayout(this);
        l.setGravity(Gravity.CENTER_VERTICAL);
        l.setPadding(dp(16), 0, dp(8), 0);
        l.setBackgroundColor(0xff1b2321);
        l.setVisibility(View.GONE);
        TextView t = new TextView(this);
        t.setText(R.string.demo_bar);
        t.setTextColor(0xffe8ecea);
        t.setTextSize(15);
        l.addView(t, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        Button stop = new Button(this, null, android.R.attr.borderlessButtonStyle);
        stop.setAllCaps(false);
        stop.setText(R.string.demo_stop);
        stop.setTextColor(0xff5fe0b0);
        stop.setOnClickListener(v -> {
            showDemo(false);
            web.loadUrl("about:blank");
        });
        l.addView(stop);
        return l;
    }

    private void showDemo(boolean on) {
        demo = on ? new Demo(getAssets()) : null;
        loaded = false;
        bar.setVisibility(on ? View.VISIBLE : View.GONE);
        ((FrameLayout.LayoutParams) web.getLayoutParams()).bottomMargin = on ? dp(48) : 0;
        web.requestLayout();
        if (on) web.loadUrl(PAGE);
        refresh();
    }

    private TextView label(int size, int color) {
        TextView t = new TextView(this);
        t.setTextSize(size);
        t.setTextColor(color);
        t.setGravity(Gravity.CENTER);
        t.setPadding(0, dp(14), 0, 0);
        t.setLayoutParams(new LinearLayout.LayoutParams( // over de volle breedte telt setMaxWidth niet
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        return t;
    }

    private int dp(int n) { return Math.round(n * getResources().getDisplayMetrics().density); }

    /** Kiest wat er te zien is: het dashboard, of de eerstvolgende stap. */
    private void refresh() {
        BluetoothAdapter a = BluetoothAdapter.getDefaultAdapter();
        if (demo != null) {
            panel.setVisibility(View.GONE);
        } else if (a == null) {
            step(R.string.none_title, 0, 0, null);
        } else if (!allowed()) {
            step(R.string.ask_title, R.string.ask_text, R.string.ask_button, this::ask);
        } else if (!a.isEnabled()) {
            step(R.string.off_title, R.string.off_text, R.string.off_button,
                    () -> open(new Intent(BluetoothAdapter.ACTION_REQUEST_ENABLE)));
        } else if (loaded) {
            panel.setVisibility(View.GONE);
        } else if (!pairedWithComputer(a)) {
            step(R.string.pair_title, R.string.pair_text, R.string.settings_button, this::bluetoothSettings);
        } else {
            step(R.string.wait_title, R.string.wait_text, R.string.settings_button, this::bluetoothSettings);
        }
    }

    private void step(int head, int body, int action, Runnable todo) {
        title.setText(head);
        text.setVisibility(body == 0 ? View.GONE : View.VISIBLE);
        if (body != 0) text.setText(body);
        button.setVisibility(action == 0 ? View.GONE : View.VISIBLE);
        if (action != 0) button.setText(action);
        button.setOnClickListener(v -> todo.run());
        panel.setVisibility(View.VISIBLE);
    }

    private boolean allowed() {
        return Build.VERSION.SDK_INT < 31
                || checkSelfPermission(Manifest.permission.BLUETOOTH_CONNECT) == PackageManager.PERMISSION_GRANTED;
    }

    private void ask() {
        // Na twee keer weigeren vraagt Android het niet meer; dan kan het alleen nog in de instellingen.
        if (refused) open(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + getPackageName())));
        else if (Build.VERSION.SDK_INT >= 31) requestPermissions(new String[] {Manifest.permission.BLUETOOTH_CONNECT}, 1);
    }

    @Override public void onRequestPermissionsResult(int code, String[] names, int[] results) {
        refused = Build.VERSION.SDK_INT >= 31 && !allowed()
                && !shouldShowRequestPermissionRationale(Manifest.permission.BLUETOOTH_CONNECT);
        refresh();
    }

    private void bluetoothSettings() { open(new Intent(Settings.ACTION_BLUETOOTH_SETTINGS)); }

    /** Fabrikanten schermen zo'n scherm soms af of laten het weg; dan de gewone instellingen. */
    private void open(Intent i) {
        try {
            startActivity(i);
        } catch (SecurityException | ActivityNotFoundException e) {
            Log.w(Link.TAG, "openen: " + e);
            startActivity(new Intent(Settings.ACTION_SETTINGS));
        }
    }

    private static boolean pairedWithComputer(BluetoothAdapter a) {
        for (BluetoothDevice d : a.getBondedDevices()) {
            BluetoothClass c = d.getBluetoothClass();
            if (c != null && c.getMajorDeviceClass() == BluetoothClass.Device.Major.COMPUTER) return true;
        }
        return false;
    }

    private void connected() {
        boolean old = lostAt != 0 && SystemClock.elapsedRealtime() - lostAt > RELOAD_AFTER;
        lostAt = 0;
        root.removeCallbacks(sleep);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        if (demo != null) showDemo(false); // het echte dashboard gaat voor
        if (!loaded || old) web.loadUrl(PAGE);
    }

    private void lost() {
        if (lostAt == 0) lostAt = SystemClock.elapsedRealtime();
        root.removeCallbacks(sleep);
        root.postDelayed(sleep, SLEEP_AFTER);
    }

    @Override protected void onStart() {
        super.onStart();
        IntentFilter f = new IntentFilter(BluetoothAdapter.ACTION_STATE_CHANGED);
        f.addAction(BluetoothDevice.ACTION_BOND_STATE_CHANGED);
        registerReceiver(changes, f); // alleen berichten van Android zelf
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        root.removeCallbacks(sleep);
        root.postDelayed(sleep, SLEEP_AFTER);
        link = new Link(() -> runOnUiThread(this::connected), () -> runOnUiThread(this::lost));
        link.start();
        web.onResume();
        refresh();
    }

    @Override protected void onStop() {
        root.removeCallbacks(sleep);
        unregisterReceiver(changes);
        web.onPause();
        link.stop();
        if (loaded && lostAt == 0) lostAt = SystemClock.elapsedRealtime();
        super.onStop();
    }

    @Override protected void onDestroy() {
        web.destroy();
        super.onDestroy();
    }

    @SuppressWarnings("deprecation") // de opvolger bestaat pas vanaf Android 11
    @Override public void onWindowFocusChanged(boolean focus) {
        super.onWindowFocusChanged(focus);
        if (focus) root.setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY | View.SYSTEM_UI_FLAG_FULLSCREEN
                | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
    }

    private final class Client extends WebViewClient {
        @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest q) {
            Uri u = q.getUrl();
            if (!"http".equals(u.getScheme())) return null;
            Http.Response r;
            Demo example = demo;
            try {
                if (!"localhost".equals(u.getHost())) throw new IOException("onbekend adres");
                String path = u.getEncodedPath() + (u.getEncodedQuery() == null ? "" : "?" + u.getEncodedQuery());
                boolean write = q.getRequestHeaders().containsKey("X-Dashboard");
                r = example != null ? example.answer(path) : link.request(q.getMethod(), path, write);
            } catch (IOException e) {
                r = new Http.Response();
                r.status = 503;
            }
            if (q.isForMainFrame()) {
                boolean ok = r.status == 200;
                Log.i(Link.TAG, "pagina: " + r.status);
                runOnUiThread(() -> {
                    loaded = ok && example == null && demo == null;
                    refresh();
                });
            }
            String type = r.headers.get("content-type");
            String mime = type == null ? "text/plain" : type.split(";")[0].trim();
            return new WebResourceResponse(mime, "utf-8", r.status, r.reason.isEmpty() ? "-" : r.reason,
                    Collections.singletonMap("Cache-Control", "no-store"), new ByteArrayInputStream(r.body));
        }

        @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest q) { return true; }

        /** Android kan de weergave bij geheugengebrek stoppen; zonder dit stopt de hele app mee. */
        @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
            recreate();
            return true;
        }
    }
}
