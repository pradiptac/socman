package app.communityos.phone

import android.app.Activity
import android.app.ActivityManager
import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.os.BatteryManager
import android.os.Build
import android.os.UserManager
import android.provider.MediaStore
import android.provider.Settings
import android.util.Base64
import java.security.MessageDigest
import java.security.SecureRandom
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.PBEKeySpec

/**
 * Keeps a phone of the society in this one app. It works only on a phone that was given to the app while it was
 * empty, so that nobody's own phone can be locked by it.
 */
internal class Lock(private val context: Context) {
  private val policy = context.getSystemService(DevicePolicyManager::class.java)
  private val owner = ComponentName(context, Owner::class.java)
  private val home = ComponentName(context, "${context.packageName}.Home")
  private val kept = context.getSharedPreferences("phone-lock", Context.MODE_PRIVATE)

  fun isOwner() = policy.isDeviceOwnerApp(context.packageName)

  fun state() = mapOf(
    "owner" to isOwner(),
    "locked" to isLocked(),
    "hasCode" to kept.contains(HASH),
    "waitSeconds" to waitSeconds(),
  )

  private fun isLocked() =
    context.getSystemService(ActivityManager::class.java).lockTaskModeState != ActivityManager.LOCK_TASK_MODE_NONE

  fun lock(activity: Activity) {
    if (!isOwner()) return
    policy.setLockTaskPackages(owner, allowed())
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
      // The clock and battery, turning the phone off, and its own screen lock if it has one. Messages too, for an alarm
      // while the screen is off; Android wants the home button with them, which leads back here.
      var features = DevicePolicyManager.LOCK_TASK_FEATURE_SYSTEM_INFO or
        DevicePolicyManager.LOCK_TASK_FEATURE_GLOBAL_ACTIONS or
        DevicePolicyManager.LOCK_TASK_FEATURE_KEYGUARD or
        DevicePolicyManager.LOCK_TASK_FEATURE_NOTIFICATIONS or
        DevicePolicyManager.LOCK_TASK_FEATURE_HOME
      // Otherwise the camera or the dialer could open other apps on top of themselves.
      if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
        features = features or DevicePolicyManager.LOCK_TASK_FEATURE_BLOCK_ACTIVITY_START_IN_TASK
      }
      policy.setLockTaskFeatures(owner, features)
    }
    // Starting without the apps would be a way around.
    policy.addUserRestriction(owner, UserManager.DISALLOW_SAFE_BOOT)
    policy.setGlobalSetting(
      owner,
      Settings.Global.STAY_ON_WHILE_PLUGGED_IN,
      (BatteryManager.BATTERY_PLUGGED_AC or BatteryManager.BATTERY_PLUGGED_USB or BatteryManager.BATTERY_PLUGGED_WIRELESS).toString(),
    )
    // Questions of the phone do not show while it is locked.
    allow(android.Manifest.permission.CAMERA)
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) allow(android.Manifest.permission.POST_NOTIFICATIONS)
    beHome(true)
    if (activity.componentName != home) {
      // Otherwise the home button would open the app a second time beside this one. The one that starts now locks.
      activity.startActivity(homeScreen().addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
      activity.finishAndRemoveTask()
    } else if (!isLocked()) {
      activity.startLockTask()
    }
  }

  private fun allow(permission: String) =
    policy.setPermissionGrantState(owner, context.packageName, permission, DevicePolicyManager.PERMISSION_GRANT_STATE_GRANTED)

  /** This app, and those of the phone that it opens: to call a household, take a photo and choose one. */
  private fun allowed(): Array<String> {
    val helpers = listOf(
      Intent(Intent.ACTION_DIAL),
      Intent(MediaStore.ACTION_IMAGE_CAPTURE),
      Intent(Intent.ACTION_GET_CONTENT).setType("image/*").addCategory(Intent.CATEGORY_OPENABLE),
      // It asks whether to take a photo or to choose one.
      Intent(Intent.ACTION_CHOOSER),
    ).mapNotNull { context.packageManager.resolveActivity(it, PackageManager.MATCH_SYSTEM_ONLY)?.activityInfo?.packageName }
    return (listOf(context.packageName) + helpers).distinct().toTypedArray()
  }

  private fun homeScreen() = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME).setPackage(context.packageName)

  /** The first screen after the phone starts, and where its home button leads. */
  private fun beHome(on: Boolean) {
    context.packageManager.setComponentEnabledSetting(
      home,
      if (on) PackageManager.COMPONENT_ENABLED_STATE_ENABLED else PackageManager.COMPONENT_ENABLED_STATE_DISABLED,
      PackageManager.DONT_KILL_APP,
    )
    if (on) {
      val filter = IntentFilter(Intent.ACTION_MAIN).apply {
        addCategory(Intent.CATEGORY_HOME)
        addCategory(Intent.CATEGORY_DEFAULT)
      }
      policy.addPersistentPreferredActivity(owner, filter, home)
    } else {
      policy.clearPackagePersistentPreferredActivities(owner, context.packageName)
    }
  }

  /** It stays the first screen, so that a phone that is turned off now is locked when it starts. */
  fun leave(activity: Activity, code: String): String = check(code).also {
    if (it != OK) return@also
    if (isLocked()) activity.stopLockTask()
    try {
      activity.startActivity(Intent(Settings.ACTION_SETTINGS))
    } catch (problem: RuntimeException) {
      // Nothing else opened, so the phone must not stay open here.
      activity.startLockTask()
      throw problem
    }
  }

  @Suppress("DEPRECATION") // There is no other way to give a phone back without emptying it.
  fun release(activity: Activity, code: String): String = check(code).also {
    if (it != OK) return@also
    if (isLocked()) activity.stopLockTask()
    beHome(false)
    policy.clearUserRestriction(owner, UserManager.DISALLOW_SAFE_BOOT)
    policy.setGlobalSetting(owner, Settings.Global.STAY_ON_WHILE_PLUGGED_IN, "0")
    policy.clearDeviceOwnerApp(context.packageName)
    kept.edit().clear().apply()
  }

  /** Only once. Changing it means giving the phone back first, which needs the old one. */
  fun setCode(code: String) {
    require(isOwner() && !kept.contains(HASH) && code.length in 6..12)
    val salt = ByteArray(16).also { SecureRandom().nextBytes(it) }
    kept.edit().putString(SALT, text(salt)).putString(HASH, text(hash(code, salt))).commit()
  }

  private fun check(code: String): String {
    if (waitSeconds() > 0) return WAIT
    val salt = kept.getString(SALT, null) ?: return WRONG
    val right = MessageDigest.isEqual(hash(code, bytes(salt)), bytes(kept.getString(HASH, "")!!))
    val wrong = if (right) 0 else kept.getInt(TRIES, 0) + 1
    kept.edit().putInt(TRIES, wrong % MAX_TRIES)
      .putLong(UNTIL, if (wrong == MAX_TRIES) System.currentTimeMillis() + PAUSE else 0).commit()
    return if (right) OK else if (wrong == MAX_TRIES) WAIT else WRONG
  }

  // At most the whole pause, in case the clock of the phone was wrong when it began.
  private fun waitSeconds() = ((kept.getLong(UNTIL, 0) - System.currentTimeMillis()).coerceIn(0, PAUSE) / 1000).toInt()

  private fun hash(code: String, salt: ByteArray) =
    SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(PBEKeySpec(code.toCharArray(), salt, 200_000, 256)).encoded

  private fun text(raw: ByteArray) = Base64.encodeToString(raw, Base64.NO_WRAP)

  private fun bytes(text: String) = Base64.decode(text, Base64.NO_WRAP)

  private companion object {
    const val OK = "ok"
    const val WRONG = "wrong"
    const val WAIT = "wait"
    const val SALT = "salt"
    const val HASH = "hash"
    const val TRIES = "tries"
    const val UNTIL = "until"
    const val MAX_TRIES = 5
    const val PAUSE = 5 * 60_000L
  }
}
