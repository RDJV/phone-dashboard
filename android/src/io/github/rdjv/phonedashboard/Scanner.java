package io.github.rdjv.phonedashboard;

import android.app.Activity;
import android.graphics.Color;
import android.graphics.ImageFormat;
import android.hardware.Camera;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.Log;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.ViewGroup;
import java.io.IOException;
import java.util.List;

/**
 * Shows the camera until it sees the code of the computer. Pictures are only looked at in memory.
 * The old camera interface is enough for this, and is the same from Android 5 on.
 */
@SuppressWarnings("deprecation")
final class Scanner extends ViewGroup implements SurfaceHolder.Callback {
    interface Result {
        void found(PairCode code);
        void failed();
    }

    private final Activity activity;
    private final Result result;
    private final SurfaceView view;
    private final HandlerThread thread = new HandlerThread("scanner");
    private final Handler reader;
    private Camera camera;
    private int id;
    private boolean closed;

    Scanner(Activity activity, Result result) {
        super(activity);
        this.activity = activity;
        this.result = result;
        setBackgroundColor(Color.BLACK);
        thread.start();
        reader = new Handler(thread.getLooper());
        view = new SurfaceView(activity);
        view.getHolder().addCallback(this);
        addView(view);
        try {
            open();
        } catch (RuntimeException e) { // in use by another app, or blocked by the administrator
            Log.w(Link.TAG, "camera: " + e);
            release();
        }
    }

    boolean works() { return camera != null; }

    /** Stops the camera. Must be called when the scanner goes off the screen. */
    void close() {
        closed = true;
        release();
        thread.quit();
    }

    private void open() {
        Camera.CameraInfo info = new Camera.CameraInfo();
        for (int i = Camera.getNumberOfCameras() - 1; i >= 0; i--) { // some tablets only have one at the front
            Camera.getCameraInfo(i, info);
            id = i;
            if (info.facing == Camera.CameraInfo.CAMERA_FACING_BACK) break;
        }
        camera = Camera.open(id);
        Camera.Parameters p = camera.getParameters();
        Camera.Size best = null;
        for (Camera.Size s : p.getSupportedPreviewSizes()) { // large enough to read, small enough to be quick
            if (s.width <= 1280 && s.height <= 960 && (best == null || s.width * s.height > best.width * best.height)) best = s;
        }
        if (best != null) p.setPreviewSize(best.width, best.height);
        p.setPreviewFormat(ImageFormat.NV21);
        List<String> focus = p.getSupportedFocusModes();
        for (String mode : new String[] {Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE,
                Camera.Parameters.FOCUS_MODE_CONTINUOUS_VIDEO, Camera.Parameters.FOCUS_MODE_MACRO}) {
            if (focus != null && focus.contains(mode)) {
                p.setFocusMode(mode);
                break;
            }
        }
        camera.setParameters(p);
    }

    private void release() {
        if (camera == null) return;
        camera.setOneShotPreviewCallback(null);
        camera.stopPreview();
        camera.release();
        camera = null;
    }

    /** How far the picture must be turned to be upright on the screen. */
    private int turn() {
        Camera.CameraInfo info = new Camera.CameraInfo();
        Camera.getCameraInfo(id, info);
        int screen = 0;
        switch (activity.getWindowManager().getDefaultDisplay().getRotation()) {
            case Surface.ROTATION_90: screen = 90; break;
            case Surface.ROTATION_180: screen = 180; break;
            case Surface.ROTATION_270: screen = 270; break;
            default: break;
        }
        if (info.facing == Camera.CameraInfo.CAMERA_FACING_FRONT) return (720 - info.orientation - screen) % 360; // mirrored
        return (info.orientation - screen + 360) % 360;
    }

    @Override protected void onLayout(boolean changed, int l, int t, int r, int b) {
        int w = r - l, h = b - t;
        if (camera == null || w == 0 || h == 0) return;
        int turn = turn();
        camera.setDisplayOrientation(turn);
        Camera.Size s = camera.getParameters().getPreviewSize();
        int pw = turn % 180 == 0 ? s.width : s.height, ph = turn % 180 == 0 ? s.height : s.width;
        float scale = Math.min((float) w / pw, (float) h / ph);
        int vw = Math.round(pw * scale), vh = Math.round(ph * scale);
        view.layout((w - vw) / 2, (h - vh) / 2, (w + vw) / 2, (h + vh) / 2);
    }

    @Override public void surfaceCreated(SurfaceHolder h) {
        if (camera == null) return;
        try {
            camera.setPreviewDisplay(h);
            camera.startPreview();
            next();
        } catch (IOException | RuntimeException e) {
            Log.w(Link.TAG, "camera: " + e);
            post(result::failed);
        }
    }

    @Override public void surfaceChanged(SurfaceHolder h, int format, int w, int height) {}

    @Override public void surfaceDestroyed(SurfaceHolder h) {
        if (camera != null) camera.stopPreview();
    }

    /** Asks for one picture at a time, so that a slow phone does not fall behind. */
    private void next() {
        if (closed || camera == null) return;
        camera.setOneShotPreviewCallback((data, c) -> {
            Camera.Size s = c.getParameters().getPreviewSize();
            reader.post(() -> {
                String text = QrReader.read(data, s.width, s.height);
                PairCode code = text == null ? null : PairCode.parse(text);
                activity.runOnUiThread(() -> {
                    if (closed) return;
                    if (code == null) next();
                    else result.found(code);
                });
            });
        });
    }

    @Override protected void onMeasure(int w, int h) {
        setMeasuredDimension(View.MeasureSpec.getSize(w), View.MeasureSpec.getSize(h));
        measureChildren(w, h);
    }
}
