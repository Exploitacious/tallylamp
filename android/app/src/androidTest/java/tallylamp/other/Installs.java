package tallylamp.other;

import android.app.Activity;
import android.content.ComponentName;
import android.content.pm.PackageManager;
import android.os.Bundle;

/** Takes the player of this package off the box, or puts it back, as far as any app can tell: only its own package may. */
public class Installs extends Activity {
    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        int to = getIntent().getBooleanExtra("there", true) ? PackageManager.COMPONENT_ENABLED_STATE_DEFAULT : PackageManager.COMPONENT_ENABLED_STATE_DISABLED;
        getPackageManager().setComponentEnabledSetting(new ComponentName(this, OtherPlayer.class), to, PackageManager.DONT_KILL_APP);
        finish();
    }
}
