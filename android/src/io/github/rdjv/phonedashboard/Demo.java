package io.github.rdjv.phonedashboard;

import android.content.res.AssetManager;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.text.SimpleDateFormat;
import java.util.Arrays;
import java.util.Date;
import java.util.Locale;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * The example: the same page as from the computer, with made-up numbers. It shows what the app does
 * without a computer nearby. The page and the translations come from web/ when the app is built.
 */
final class Demo {
    private final AssetManager assets;
    private final String lang;
    private final JSONObject texts; // English text -> translation; empty for English

    Demo(AssetManager assets) {
        this.assets = assets;
        String l = Locale.getDefault().getLanguage();
        if (l.equals("no") || l.equals("nn")) l = "nb";
        JSONObject t = new JSONObject();
        if (Arrays.asList("nl", "de", "fr", "es", "it", "nb", "sv").contains(l)) {
            try {
                t = new JSONObject(read("lang/" + l + ".json"));
            } catch (IOException | JSONException e) {
                l = "en";
            }
        } else {
            l = "en";
        }
        lang = l;
        texts = t;
    }

    Http.Response answer(String path) throws IOException {
        Http.Response r = new Http.Response();
        r.status = 200;
        r.reason = "OK";
        if (path.startsWith("/d/")) {
            String all = texts.length() == 0 ? "{}" : "{\"" + lang + "\":" + texts + "}";
            r.headers.put("content-type", "text/html");
            r.body = read("display.html").replace("/*TEXTS*/{}", all).replace("LOGO_URI", "data:,").getBytes("UTF-8");
        } else if (path.startsWith("/stats/")) {
            r.headers.put("content-type", "application/json");
            try {
                r.body = stats(System.currentTimeMillis() / 1000.0).toString().getBytes("UTF-8");
            } catch (JSONException e) {
                throw new IOException(e);
            }
        } else {
            r.status = 404;
        }
        return r;
    }

    private JSONObject stats(double s) throws JSONException {
        JSONArray t = new JSONArray();
        t.put(tile(tr("%s temperature").replace("%s", "GPU"), "°C", 63 + wave(s, 47, 4), 100).put("warn", 80).put("hot", 88).put("big", true));
        t.put(tile(tr("CPU load"), "%", 38 + wave(s, 31, 17) + wave(s, 7, 6), 100).put("big", true));
        t.put(tile(tr("%s load").replace("%s", "GPU"), "%", 72 + wave(s, 23, 14), 100));
        t.put(tile("RAM", "GB", 19 + wave(s, 90, 1.5), 32));
        t.put(tile(tr("%s power").replace("%s", "GPU"), "W", 214 + wave(s, 23, 30), 320));
        t.put(tile("Download", "MB/s", 6 + wave(s, 13, 5), 0));
        t.put(text(tr("Clock"), new SimpleDateFormat("HH:mm", Locale.ROOT).format(new Date())));
        t.put(tile(tr("Tokens today"), "tokens", 4_830_000, 0));

        JSONArray live = new JSONArray();
        live.put(row("Webshop", tr("Thinking"), "1,2M", "work"));
        live.put(row("Tests", tr("Searching the code"), "240k", "work").put("c", true));
        live.put(row("Photo album", tr("Writing a reply"), "860k", "work"));
        live.put(row("Website", tr("Waiting for you"), "310k", "wait"));
        t.put(list(tr("Who is working on what"), "3" + tr(" working"), live));

        JSONArray use = new JSONArray();
        use.put(bar("Webshop", "2,6M", 1));
        use.put(bar("Photo album", "1,4M", .54));
        use.put(bar("Website", "830k", .32));
        t.put(list(tr("Tokens by project"), tr("today"), use));

        JSONArray limits = new JSONArray();
        limits.put(bar(tr("5-hour limit"), "42%", .42));
        limits.put(bar(tr("Weekly limit"), "27%", .27));
        t.put(list(tr("Limits"), "", limits));

        for (int i = 0; i < t.length(); i++) t.getJSONObject(i).put("id", "demo" + i);
        return new JSONObject().put("tiles", t).put("rotate", 0).put("lang", lang);
    }

    private static double wave(double s, double period, double size) { return size * Math.sin(2 * Math.PI * s / period); }

    private static JSONObject tile(String label, String unit, double value, double max) throws JSONException {
        JSONObject o = new JSONObject().put("label", label).put("unit", unit).put("value", value);
        return max > 0 ? o.put("max", max) : o;
    }

    private static JSONObject text(String label, String text) throws JSONException {
        return new JSONObject().put("label", label).put("unit", "").put("text", text);
    }

    private static JSONObject list(String label, String text, JSONArray rows) throws JSONException {
        return text(label, text).put("kind", "list").put("rows", rows);
    }

    private JSONObject row(String name, String sub, String value, String state) throws JSONException {
        return new JSONObject().put("n", name).put("s", sub).put("v", dec(value)).put("st", state);
    }

    private JSONObject bar(String name, String value, double share) throws JSONException {
        return new JSONObject().put("n", name).put("v", dec(value)).put("p", share);
    }

    private String dec(String v) { return lang.equals("en") ? v.replace(',', '.') : v; }

    private String tr(String en) { return texts.optString(en, en); }

    private String read(String name) throws IOException {
        try (InputStream in = assets.open(name)) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] b = new byte[8192];
            for (int n; (n = in.read(b)) > 0; ) out.write(b, 0, n);
            return out.toString("UTF-8");
        }
    }
}
