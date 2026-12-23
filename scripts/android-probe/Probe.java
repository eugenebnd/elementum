package org.elementum.probe;

import android.app.Activity;
import android.os.Bundle;
import android.util.Log;
import java.io.BufferedReader;
import java.io.InputStreamReader;

public class Probe extends Activity {
    private static final String TAG = "ElementumTest";
    private int run(String name) throws Exception {
        String dir = getApplicationInfo().nativeLibraryDir;
        ProcessBuilder b = new ProcessBuilder(dir + "/lib" + name + ".so",
            "-test.run=^Test(AppListener|SessionListens|InterfaceSettingsKeepPort)$", "-test.v", "-test.timeout=30s");
        b.directory(getCacheDir());
        b.environment().put("TMPDIR", getCacheDir().getAbsolutePath());
        b.environment().put("HOME", getFilesDir().getAbsolutePath());
        b.environment().put("LD_LIBRARY_PATH", dir);
        Process p = b.redirectErrorStream(true).start();
        try (BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream()))) {
            String line;
            while ((line = r.readLine()) != null) Log.i(TAG, name + ": " + line);
        }
        return p.waitFor();
    }
    public void onCreate(Bundle state) {
        super.onCreate(state);
        new Thread(() -> {
            try {
                Log.i(TAG, "sdk=" + android.os.Build.VERSION.SDK_INT + " uid=" + android.os.Process.myUid());
                int base = run("stock");
                int patched = run("candidate");
                Log.i(TAG, "RESULT stock=" + base + " candidate=" + patched);
            } catch (Exception e) { Log.e(TAG, "RESULT error", e); }
        }).start();
    }
}
