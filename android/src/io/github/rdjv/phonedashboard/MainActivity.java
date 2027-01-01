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
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.SystemClock;
import android.provider.Settings;
import android.text.TextUtils;
import android.util.Log;
import android.util.TypedValue;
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
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Shows the computer's dashboard full screen. All data comes in through Link. While there is no
 * dashboard yet, a screen of the app's own explains what has to be done.
 */
public final class MainActivity extends Activity {
    // The computer fills in which device this is. With ?venster the page does not try to go full screen
    // itself, because the app already is. New programs also know ?window, but up to 0.16.0 only this name.
    private static final String PAGE = "http://localhost/d/bluetooth?venster";
    private static final String DOWNLOAD = "rdjv.github.io/phone-dashboard"; // docs/index.html
    private static final String PRIVACY = "https://github.com/RDJV/phone-dashboard/blob/main/PRIVACY.md";
    private static final long RELOAD_AFTER = 30_000; // the computer may have a newer page by now
    private static final long SLEEP_AFTER = 10 * 60_000; // without a computer the screen may turn off

    private static final long NAME_TIME = 2500; // how long the name of the computer stays next to the button
    private static final String CHOSEN = "computer"; // in the preferences: the address of the computer that goes first
    private static final Pattern BACKGROUND = Pattern.compile("\"background\":\"(#[0-9a-fA-F]{6})\""); // in /stats

    private static final int CAMERA = 2; // number of the question for permission

    private FrameLayout root;
    private WebView web;
    private View panel, bar, computer;
    private LinearLayout strip; // below the dashboard, with the button to switch between computers
    private TextView number, name;
    private TextView title, text;
    private Button button, scan;
    private LinearLayout camera; // the scanner with its explanation, or null
    private Scanner scanner;
    private Link link;
    private boolean loaded, refused, refusedCamera, noCamera, pairFailed;
    private volatile Demo demo; // null = the real dashboard
    private String page; // the address of the computer that the page came from
    private int stripColor = Color.BLACK;
    private long lostAt; // 0 = connected, or never connected yet
    private final Runnable sleep = () -> getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);

    private final Runnable hideName = () -> name.setVisibility(View.GONE);

    private final BroadcastReceiver changes = new BroadcastReceiver() {
        @SuppressWarnings("deprecation") // the successor only exists from Android 13 on
        @Override public void onReceive(Context c, Intent i) {
            BluetoothDevice d = i.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE);
            // Refused, or not confirmed in time.
            if (d != null && Computers.code != null && d.getAddress().equals(Computers.code.address)
                    && i.getIntExtra(BluetoothDevice.EXTRA_BOND_STATE, 0) == BluetoothDevice.BOND_NONE) pairingFailed();
            refresh();
        }
    };

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        try {
            Http.version = getPackageManager().getPackageInfo(getPackageName(), 0).versionName;
        } catch (android.content.pm.PackageManager.NameNotFoundException e) { /* this is the app itself */ }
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
        root.addView(strip = strip(), new FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(50), Gravity.BOTTOM));
        if (Build.VERSION.SDK_INT >= 28) {
            // From Android 15 on, an app always continues behind the camera in the screen.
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
        scan = new Button(this);
        scan.setAllCaps(false);
        scan.setTextSize(17);
        scan.setPadding(dp(24), 0, dp(24), 0);
        scan.setText(R.string.scan_button);
        scan.setOnClickListener(v -> scan());
        l.addView(scan, new LinearLayout.LayoutParams(p));
        // Someone who installs only the app does not know yet that it needs a program on the computer.
        TextView note = label(15, 0xff9fb0aa);
        note.setMaxWidth(dp(460));
        note.setText(R.string.program_note);
        l.addView(note);
        LinearLayout.LayoutParams wrap = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        Button address = new Button(this, null, android.R.attr.borderlessButtonStyle);
        address.setAllCaps(false);
        address.setTextSize(16);
        address.setText(DOWNLOAD);
        address.setTextColor(0xff5fe0b0);
        address.setOnClickListener(v -> browse("https://" + DOWNLOAD + "/"));
        l.addView(address, new LinearLayout.LayoutParams(wrap));
        Button share = new Button(this);
        share.setAllCaps(false);
        share.setTextSize(16);
        share.setPadding(dp(24), 0, dp(24), 0);
        share.setText(R.string.share_button);
        share.setOnClickListener(v -> share());
        l.addView(share, new LinearLayout.LayoutParams(wrap));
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
            if (!browse(PRIVACY)) privacy.setText(PRIVACY); // no browser
        });
        l.addView(privacy, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        ScrollView s = new ScrollView(this); // on a small screen with large letters it does not always fit
        s.setFillViewport(true);
        s.setBackgroundColor(Color.BLACK);
        s.addView(l);
        return s;
    }

    private boolean browse(String url) {
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url)));
            return true;
        } catch (ActivityNotFoundException e) {
            return false;
        }
    }

    /** Lets the user send the download page to the computer, with an app of their choice. */
    private void share() {
        Intent i = new Intent(Intent.ACTION_SEND).setType("text/plain")
                .putExtra(Intent.EXTRA_SUBJECT, "Phone Dashboard")
                .putExtra(Intent.EXTRA_TEXT, "https://" + DOWNLOAD + "/");
        startActivity(Intent.createChooser(i, getString(R.string.share_button)));
    }

    /** Shown below the example, so that nobody takes the numbers for real. */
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
        listed();
        if (on) web.loadUrl(PAGE);
        refresh();
    }

    /** A small square with the number of the computer on the screen. After a tap its name is next to it for a moment. */
    private LinearLayout strip() {
        LinearLayout l = new LinearLayout(this);
        l.setGravity(Gravity.CENTER_VERTICAL);
        l.setBackgroundColor(stripColor);
        l.setVisibility(View.GONE);
        FrameLayout b = new FrameLayout(this);
        b.setPadding(dp(10), dp(4), dp(10), dp(10)); // you can also hit it just outside its edge
        FrameLayout box = new FrameLayout(this);
        box.setBackground(box());
        ImageView icon = new ImageView(this);
        icon.setImageResource(R.drawable.computer);
        box.addView(icon, new FrameLayout.LayoutParams(dp(24), dp(24), Gravity.CENTER));
        number = new TextView(this);
        number.setTextColor(0xff5fe0b0);
        number.setTextSize(TypedValue.COMPLEX_UNIT_DIP, 10); // it has to fit in the icon
        number.setTypeface(null, android.graphics.Typeface.BOLD);
        number.setIncludeFontPadding(false);
        number.setGravity(Gravity.CENTER);
        FrameLayout.LayoutParams p = new FrameLayout.LayoutParams(dp(24), dp(14), Gravity.CENTER_HORIZONTAL);
        p.topMargin = dp(9); // the screen in the icon
        box.addView(number, p);
        b.addView(box, new FrameLayout.LayoutParams(dp(36), dp(36)));
        b.setFocusable(true);
        b.setOnClickListener(v -> {
            String a = link == null ? null : link.computers.next();
            if (a == null) return;
            preferences().edit().putString(CHOSEN, a).apply();
            showName();
        });
        l.addView(computer = b);
        name = new TextView(this);
        name.setTextColor(0xffe8ecea);
        name.setTextSize(15);
        name.setSingleLine();
        name.setEllipsize(TextUtils.TruncateAt.END);
        name.setMaxWidth(dp(260));
        name.setGravity(Gravity.CENTER_VERTICAL);
        name.setPadding(dp(12), 0, dp(12), 0);
        name.setBackground(box());
        name.setVisibility(View.GONE);
        name.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        LinearLayout.LayoutParams n = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, dp(36));
        n.bottomMargin = dp(3); // in line with the square
        l.addView(name, n);
        return l;
    }

    private GradientDrawable box() {
        GradientDrawable d = new GradientDrawable();
        d.setColor(0xff1b2321);
        d.setStroke(dp(1), 0xff3c4a46);
        d.setCornerRadius(dp(9));
        return d;
    }

    private void showName() {
        name.setVisibility(View.VISIBLE);
        listed();
        root.removeCallbacks(hideName);
        root.postDelayed(hideName, NAME_TIME);
    }

    /** With one computer there is no button and the dashboard gets the whole screen. */
    private void listed() {
        Computers.State s = link == null ? new Computers.State() : link.computers.state();
        boolean many = demo == null && s.count > 1, was = strip.getVisibility() == View.VISIBLE;
        strip.setVisibility(many ? View.VISIBLE : View.GONE);
        number.setText(s.number == 0 ? "" : String.valueOf(s.number));
        name.setText(s.name);
        computer.setContentDescription(getString(R.string.switch_button, s.name, s.next));
        int room = dp(demo != null ? 48 : many ? 50 : 0);
        for (View v : new View[] {web, panel}) {
            FrameLayout.LayoutParams p = (FrameLayout.LayoutParams) v.getLayoutParams();
            if (p.bottomMargin == room) continue;
            p.bottomMargin = room;
            v.requestLayout();
        }
        if (many && !was) showName();
    }

    private SharedPreferences preferences() { return getPreferences(MODE_PRIVATE); }

    private TextView label(int size, int color) {
        TextView t = new TextView(this);
        t.setTextSize(size);
        t.setTextColor(color);
        t.setGravity(Gravity.CENTER);
        t.setPadding(0, dp(14), 0, 0);
        t.setLayoutParams(new LinearLayout.LayoutParams( // setMaxWidth does not count over the full width
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        return t;
    }

    private int dp(int n) { return Math.round(n * getResources().getDisplayMetrics().density); }

    /** Chooses what is shown: the dashboard, or the next step. */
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
        } else if (noCamera) {
            step(R.string.camera_title, R.string.camera_text, R.string.ask_button, this::askCamera);
        } else if (pairFailed) {
            step(R.string.fail_title, R.string.fail_text, R.string.settings_button, this::bluetoothSettings);
        } else if (Computers.code != null) {
            step(R.string.code_title, R.string.code_text, R.string.settings_button, this::bluetoothSettings);
        } else if (!pairedWithComputer(a)) {
            step(R.string.pair_title, R.string.pair_text, R.string.settings_button, this::bluetoothSettings);
        } else {
            step(R.string.wait_title, R.string.wait_text, R.string.settings_button, this::bluetoothSettings);
        }
    }

    /** Opens the camera to scan the code that the computer shows. */
    private void scan() {
        noCamera = pairFailed = false;
        if (Build.VERSION.SDK_INT >= 23 && checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[] {Manifest.permission.CAMERA}, CAMERA);
            return;
        }
        if (camera != null) return;
        scanner = new Scanner(this, new Scanner.Result() {
            @Override public void found(PairCode code) { stopScan(); pair(code); }
            @Override public void failed() { stopScan(); noCamera = true; refresh(); }
        });
        camera = new LinearLayout(this);
        camera.setOrientation(LinearLayout.VERTICAL);
        camera.setGravity(Gravity.CENTER_HORIZONTAL);
        camera.setBackgroundColor(Color.BLACK);
        camera.setClickable(true); // so that touches do not reach what is below
        TextView hint = label(17, 0xffe8ecea);
        hint.setPadding(dp(24), dp(32), dp(24), dp(14)); // the status bar can be there for a moment
        hint.setText(R.string.scan_text);
        camera.addView(hint);
        camera.addView(scanner, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));
        Button stop = new Button(this, null, android.R.attr.borderlessButtonStyle);
        stop.setAllCaps(false);
        stop.setTextSize(17);
        stop.setText(R.string.scan_stop);
        stop.setTextColor(0xff5fe0b0);
        stop.setOnClickListener(v -> stopScan());
        camera.addView(stop, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        root.addView(camera);
        panel.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        if (!scanner.works()) {
            stopScan();
            noCamera = true;
        }
        refresh();
    }

    private void stopScan() {
        if (camera == null) return;
        scanner.close();
        root.removeView(camera);
        panel.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
        camera = null;
        scanner = null;
    }

    /** Pairs with the computer of the code. After that the computer connects by itself; see Link. */
    private void pair(PairCode code) {
        Computers.code = code;
        preferences().edit().putString(CHOSEN, code.address).apply();
        BluetoothAdapter a = BluetoothAdapter.getDefaultAdapter();
        try {
            BluetoothDevice d = a.getRemoteDevice(code.address);
            if (link != null) { // it may be connected already
                link.computers.scanned(code.address);
                if (code.address.equals(link.computers.state().address)) web.loadUrl(PAGE);
            }
            if (d.getBondState() == BluetoothDevice.BOND_NONE && !d.createBond()) pairingFailed();
        } catch (RuntimeException e) { // Bluetooth went off, or the permission is gone
            Log.w(Link.TAG, "pairing: " + e);
            pairingFailed();
        }
        refresh();
    }

    private void pairingFailed() {
        Computers.code = null;
        pairFailed = true;
    }

    private void step(int head, int body, int action, Runnable todo) {
        title.setText(head);
        text.setVisibility(body == 0 ? View.GONE : View.VISIBLE);
        if (body != 0) text.setText(body);
        button.setVisibility(action == 0 ? View.GONE : View.VISIBLE);
        if (action != 0) button.setText(action);
        button.setOnClickListener(v -> todo.run());
        // Scanning needs Bluetooth, so first the steps for that.
        BluetoothAdapter a = BluetoothAdapter.getDefaultAdapter();
        scan.setVisibility(a != null && allowed() && a.isEnabled() && !noCamera ? View.VISIBLE : View.GONE);
        panel.setVisibility(View.VISIBLE);
    }

    private boolean allowed() {
        return Build.VERSION.SDK_INT < 31
                || checkSelfPermission(Manifest.permission.BLUETOOTH_CONNECT) == PackageManager.PERMISSION_GRANTED;
    }

    private void ask() {
        // After two refusals Android no longer asks; then it is only possible in the settings.
        if (refused) open(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + getPackageName())));
        else if (Build.VERSION.SDK_INT >= 31) requestPermissions(new String[] {Manifest.permission.BLUETOOTH_CONNECT}, 1);
    }

    private void askCamera() {
        if (refusedCamera) {
            noCamera = refusedCamera = false; // after the settings, start again
            open(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + getPackageName())));
            refresh();
        } else scan();
    }

    @Override public void onRequestPermissionsResult(int code, String[] names, int[] results) {
        if (code == CAMERA) {
            if (results.length == 0) return; // broken off, for example by turning the screen
            if (results[0] == PackageManager.PERMISSION_GRANTED) { scan(); return; }
            noCamera = true;
            refusedCamera = !shouldShowRequestPermissionRationale(Manifest.permission.CAMERA);
            refresh();
            return;
        }
        refused = Build.VERSION.SDK_INT >= 31 && !allowed()
                && !shouldShowRequestPermissionRationale(Manifest.permission.BLUETOOTH_CONNECT);
        refresh();
    }

    private void bluetoothSettings() { open(new Intent(Settings.ACTION_BLUETOOTH_SETTINGS)); }

    /** Manufacturers sometimes block such a screen or leave it out; then the normal settings. */
    private void open(Intent i) {
        try {
            startActivity(i);
        } catch (SecurityException | ActivityNotFoundException e) {
            Log.w(Link.TAG, "opening: " + e);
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

    private void shown() {
        String address = link.computers.state().address;
        if (address == null) return; // gone again
        boolean other = !address.equals(page), old = other || lostAt != 0 && SystemClock.elapsedRealtime() - lostAt > RELOAD_AFTER;
        lostAt = 0;
        root.removeCallbacks(sleep);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        if (demo != null) showDemo(false); // the real dashboard goes first
        page = address;
        listed();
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
        registerReceiver(changes, f); // only messages from Android itself
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        root.removeCallbacks(sleep);
        root.postDelayed(sleep, SLEEP_AFTER);
        link = new Link(new Computers(preferences().getString(CHOSEN, null), new Computers.Listener() {
            @Override public void shown() { runOnUiThread(MainActivity.this::shown); }
            @Override public void lost() { runOnUiThread(MainActivity.this::lost); }
            @Override public void listed() { runOnUiThread(MainActivity.this::listed); }
        }));
        link.start();
        web.onResume();
        refresh();
    }

    @Override protected void onStop() {
        stopScan();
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

    @SuppressWarnings("deprecation") // the successor only exists from Android 11 on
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
                if (!"localhost".equals(u.getHost())) throw new IOException("unknown address");
                String path = u.getEncodedPath() + (u.getEncodedQuery() == null ? "" : "?" + u.getEncodedQuery());
                boolean write = q.getRequestHeaders().containsKey("X-Dashboard");
                r = example != null ? example.answer(path) : link.computers.request(q.getMethod(), path, write);
            } catch (IOException e) {
                r = new Http.Response();
                r.status = 503;
            }
            if (example == null && u.getPath().startsWith("/stats/")) paintStrip(r);
            if (q.isForMainFrame()) {
                boolean ok = r.status == 200;
                Log.i(Link.TAG, "page: " + r.status);
                runOnUiThread(() -> {
                    loaded = ok && example == null && demo == null;
                    if (loaded) {
                        if (Computers.code != null && Computers.code.address.equals(page)) Computers.code = null; // done
                        pairFailed = noCamera = false;
                        stopScan();
                    }
                    refresh();
                });
            }
            String type = r.headers.get("content-type");
            String mime = type == null ? "text/plain" : type.split(";")[0].trim();
            return new WebResourceResponse(mime, "utf-8", r.status, r.reason.isEmpty() ? "-" : r.reason,
                    Collections.singletonMap("Cache-Control", "no-store"), new ByteArrayInputStream(r.body));
        }

        /** Gives the strip below the page the background of the page. */
        private void paintStrip(Http.Response r) {
            Matcher m = BACKGROUND.matcher(new String(r.body, StandardCharsets.UTF_8));
            int color = m.find() ? Color.parseColor(m.group(1)) : stripColor;
            if (color != stripColor) runOnUiThread(() -> strip.setBackgroundColor(stripColor = color));
        }

        @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest q) { return true; }

        /** Android can stop the web view when memory runs out; without this the whole app stops with it. */
        @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
            recreate();
            return true;
        }
    }
}
