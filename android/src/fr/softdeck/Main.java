package fr.softdeck;

import android.app.*;
import android.content.*;
import android.graphics.Color;
import android.os.*;
import android.provider.Settings;
import android.view.*;
import android.webkit.*;
import android.widget.*;
import java.io.*;
import java.net.*;
import java.nio.charset.Charset;
import java.util.*;
import org.json.*;

/** Plein écran : trouve le PC (câble d'abord, puis réseau) et affiche ses touches. */
public class Main extends Activity {
    static final int PORT = 8787;
    static final Charset U = Charset.forName("UTF-8");
    final Handler ui = new Handler(Looper.getMainLooper());
    FrameLayout root;
    WebView web;
    TextView wait;
    SharedPreferences prefs;
    volatile boolean searching, front;
    volatile String host = "";
    int taps;
    static Main current;
    volatile long used; // dernier toucher ou retour à l'écran
    long firstTap;

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        // Ouverte par l'icône puis par le bouton Accueil, Android peut créer deux écrans : on ne garde que le dernier.
        if (current != null && current != this) current.finishAndRemoveTask();
        current = this;
        prefs = getSharedPreferences("sd", 0);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON | WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED | WindowManager.LayoutParams.FLAG_DISMISS_KEYGUARD);
        used = SystemClock.elapsedRealtime();
        root = new FrameLayout(this);
        root.setBackgroundColor(Color.rgb(7, 11, 22));
        wait = new TextView(this);
        wait.setTextColor(Color.rgb(233, 238, 251));
        wait.setTextSize(22);
        wait.setGravity(Gravity.CENTER);
        wait.setLineSpacing(0, 1.3f);
        wait.setText("Recherche du PC…\n\nLance SoftDeck sur le PC, puis branche le câble USB\nou utilise le même réseau Wi-Fi.");
        root.addView(wait);
        setContentView(root);
        makeWeb();
        search();
        guardCable();
    }

    void makeWeb() {
        web = new WebView(this);
        web.setBackgroundColor(Color.rgb(7, 11, 22));
        web.setVisibility(View.INVISIBLE);
        web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        web.setVerticalScrollBarEnabled(false);
        web.setHorizontalScrollBarEnabled(false);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setTextZoom(100);
        web.addJavascriptInterface(new Bridge(), "SoftDeckNative");
        web.setWebViewClient(new WebViewClient() {
            boolean failed;
            @Override public boolean shouldOverrideUrlLoading(WebView v, String url) {
                return !url.startsWith("http://" + host + "/"); // jamais ailleurs que sur le PC
            }
            @Override public void onPageStarted(WebView v, String url, android.graphics.Bitmap f) { failed = false; }
            @Override public void onReceivedError(WebView v, WebResourceRequest r, WebResourceError e) {
                if (r.isForMainFrame()) { failed = true; v.setVisibility(View.INVISIBLE); search(); }
            }
            @Override public void onPageFinished(WebView v, String url) {
                if (!failed && url.startsWith("http://")) v.setVisibility(View.VISIBLE);
            }
            // Mémoire saturée : Android a tué la page. On repart au lieu de planter.
            public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
                root.removeView(v);
                v.destroy();
                makeWeb();
                search();
                return true;
            }
        });
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));
    }

    class Bridge {
        @JavascriptInterface public String battery() {
            Intent i = registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
            if (i == null) return "null";
            int l = i.getIntExtra("level", 0), m = Math.max(1, i.getIntExtra("scale", 100));
            return "{\"level\":" + (l * 100 / m) + ",\"charging\":" + (i.getIntExtra("plugged", 0) != 0) + "}";
        }
        @JavascriptInterface public void save(String pcs) { prefs.edit().putString("pcs", pcs).apply(); }
        @JavascriptInterface public void lost() { search(); }
        @JavascriptInterface public void rest(boolean on) { awake(!on); }
        @JavascriptInterface public void dim(final boolean on) {
            ui.post(new Runnable() { public void run() {
                WindowManager.LayoutParams p = getWindow().getAttributes();
                p.screenBrightness = on ? 0.02f : WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE;
                getWindow().setAttributes(p);
            }});
        }
    }

    int plugged() {
        Intent i = registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
        return i == null ? 0 : i.getIntExtra("plugged", 0);
    }

    /** Garde l'écran allumé, ou laisse Android l'éteindre : sur un port USB, la batterie ne remonte qu'écran éteint. */
    void awake(final boolean on) {
        ui.post(new Runnable() { public void run() {
            if (on) getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }});
    }

    // ---- recherche du PC ----

    synchronized void search() {
        if (searching) return;
        searching = true;
        new Thread() { public void run() {
            int n = 0;
            while (!isFinishing()) {
                final String[] f = front || n == 0 ? find() : null;
                if (f != null) {
                    ui.post(new Runnable() { public void run() {
                        host = f[0];
                        awake(true);
                        web.loadUrl("http://" + f[0] + "/" + (f[1].isEmpty() ? "" : "?t=" + f[1]));
                    }});
                    break;
                }
                n++;
                // PC éteint : l'écran aussi, sauf sur un chargeur mural. Le PC le rallume par le câble à son retour.
                if (front && SystemClock.elapsedRealtime() - used > 600000 && plugged() != BatteryManager.BATTERY_PLUGGED_AC) awake(false);
                SystemClock.sleep(Math.min(1000 + n * 100, 4000));
            }
            searching = false;
        }}.start();
    }

    /** Renvoie {hôte:port, jeton} ou null. */
    String[] find() {
        if (ping("127.0.0.1:" + PORT, 700) != null) return new String[]{"127.0.0.1:" + PORT, ""};
        JSONObject pcs = pcs();
        String[] f = lan(pcs);
        return f != null ? f : broadcast(pcs);
    }

    JSONObject pcs() {
        try { return new JSONObject(prefs.getString("pcs", "{}")); } catch (JSONException e) { return new JSONObject(); }
    }

    /** Un PC connu qui répond sur le réseau. */
    static String[] lan(JSONObject pcs) {
        for (Iterator<String> it = pcs.keys(); it.hasNext(); ) {
            String id = it.next();
            JSONObject p = pcs.optJSONObject(id);
            JSONArray l = p == null ? null : p.optJSONArray("lan");
            for (int i = 0; l != null && i < l.length(); i++) {
                String h = l.optString(i) + ":" + p.optInt("port", PORT);
                if (id.equals(ping(h, 700))) return new String[]{h, p.optString("token")};
            }
        }
        return null;
    }

    // ---- câble muet ----

    /**
     * Le service de débogage de certaines tablettes se bloque : le câble est branché, le PC répond
     * sur le réseau, mais plus rien ne passe par l'USB. Le relancer évite de débrancher le câble.
     * Il faut l'autorisation WRITE_SECURE_SETTINGS, donnée par SoftDeck en installant l'appli par USB.
     */
    void guardCable() {
        new Thread() { public void run() {
            if (prefs.getBoolean("adbOff", false)) adb(1); // coupé au mauvais moment : on rétablit
            int bad = 0, tries = 0;
            long next = 0;
            while (!isFinishing()) {
                SystemClock.sleep(10000);
                if (!front || !configured()) { bad = 0; continue; }
                if (ping("127.0.0.1:" + PORT, 1500) != null) {
                    bad = 0;
                    if (tries > 0 && SystemClock.elapsedRealtime() > next) tries = 0;
                    if (!prefs.getBoolean("cable", false)) prefs.edit().putBoolean("cable", true).apply();
                    continue;
                }
                if (!prefs.getBoolean("cable", false) || ++bad < 3 || SystemClock.elapsedRealtime() < next || lan(pcs()) == null) continue;
                if (!adb(0)) return; // pas l'autorisation
                SystemClock.sleep(2000);
                adb(1);
                bad = 0;
                next = SystemClock.elapsedRealtime() + (tries++ == 0 ? 120000 : 1800000);
            }
        }}.start();
    }

    /** Vrai si un PC, et pas un simple chargeur, est au bout du câble. */
    boolean configured() {
        Intent i = registerReceiver(null, new IntentFilter("android.hardware.usb.action.USB_STATE"));
        return i != null && i.getBooleanExtra("connected", false) && i.getBooleanExtra("configured", false) && i.getBooleanExtra("adb", false);
    }

    boolean adb(int on) {
        try {
            if (on == 0) prefs.edit().putBoolean("adbOff", true).commit();
            Settings.Global.putInt(getContentResolver(), Settings.Global.ADB_ENABLED, on);
            if (on == 1) prefs.edit().putBoolean("adbOff", false).commit();
            return true;
        } catch (SecurityException e) {
            prefs.edit().putBoolean("adbOff", false).commit();
            return false;
        }
    }

    static String ping(String h, int ms) {
        HttpURLConnection c = null;
        try {
            c = (HttpURLConnection) new URL("http://" + h + "/ping").openConnection(Proxy.NO_PROXY);
            c.setConnectTimeout(ms);
            c.setReadTimeout(ms);
            byte[] b = new byte[64];
            int n = c.getInputStream().read(b);
            String s = n > 0 ? new String(b, 0, n, U) : "";
            return s.startsWith("SOFTDECK ") ? s.substring(9).trim() : null;
        } catch (Exception e) {
            return null;
        } finally {
            if (c != null) c.disconnect();
        }
    }

    static String[] broadcast(JSONObject pcs) {
        DatagramSocket s = null;
        try {
            s = new DatagramSocket();
            s.setBroadcast(true);
            s.setSoTimeout(700);
            byte[] q = "SOFTDECK?".getBytes(U);
            for (NetworkInterface n : Collections.list(NetworkInterface.getNetworkInterfaces()))
                for (InterfaceAddress a : n.getInterfaceAddresses())
                    if (a.getBroadcast() != null) try { s.send(new DatagramPacket(q, q.length, a.getBroadcast(), PORT)); } catch (IOException e) { /* interface suivante */ }
            DatagramPacket r = new DatagramPacket(new byte[128], 128);
            s.receive(r);
            String[] f = new String(r.getData(), 0, r.getLength(), U).split(" ");
            if (f.length < 3 || !f[0].equals("SOFTDECK")) return null;
            JSONObject p = pcs.optJSONObject(f[2]);
            return new String[]{r.getAddress().getHostAddress() + ":" + Integer.parseInt(f[1]), p == null ? "" : p.optString("token")};
        } catch (Exception e) {
            return null;
        } finally {
            if (s != null) s.close();
        }
    }

    // ---- plein écran et sortie de secours ----

    @Override protected void onResume() { super.onResume(); front = true; used = SystemClock.elapsedRealtime(); awake(true); web.onResume(); web.evaluateJavascript("window.sdWake&&sdWake()", null); }
    @Override protected void onPause() { front = false; super.onPause(); }
    @Override protected void onDestroy() { if (current == this) current = null; web.destroy(); super.onDestroy(); }
    @Override public void onBackPressed() { }

    @Override public void onWindowFocusChanged(boolean f) {
        super.onWindowFocusChanged(f);
        if (f) getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
            | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY);
    }

    /** 5 appuis rapides sur l'horloge, en haut à droite : menu. */
    @Override public boolean dispatchTouchEvent(MotionEvent e) {
        used = SystemClock.elapsedRealtime();
        if (e.getActionMasked() == MotionEvent.ACTION_DOWN) {
            float d = getResources().getDisplayMetrics().density;
            long t = SystemClock.uptimeMillis();
            if (e.getX() < root.getWidth() - 200 * d || e.getY() > 60 * d) taps = 0;
            else {
                if (taps == 0 || t - firstTap > 2500) { taps = 0; firstTap = t; }
                if (++taps >= 5) { taps = 0; menu(); }
            }
        }
        return super.dispatchTouchEvent(e);
    }

    void menu() {
        new AlertDialog.Builder(this).setTitle("SoftDeck").setItems(
            new String[]{"Chercher à nouveau le PC", "Démarrer la tablette sur SoftDeck", "Réglages Android", "Wi-Fi"},
            new DialogInterface.OnClickListener() { public void onClick(DialogInterface x, int i) {
                if (i == 0) { web.setVisibility(View.INVISIBLE); search(); }
                else go(i == 1 ? Settings.ACTION_HOME_SETTINGS : i == 2 ? Settings.ACTION_SETTINGS : Settings.ACTION_WIFI_SETTINGS);
            }}).setNegativeButton("Fermer", null).show();
    }

    void go(String a) {
        try { startActivity(new Intent(a)); } catch (ActivityNotFoundException e) { Toast.makeText(this, "Réglage absent sur cette tablette", Toast.LENGTH_LONG).show(); }
    }
}
