package app.communityos.phone

import android.content.Context
import android.content.Intent
import android.print.PrintManager
import android.provider.CalendarContract
import android.view.View
import android.view.ViewGroup
import android.webkit.WebView
import expo.modules.kotlin.exception.Exceptions
import expo.modules.kotlin.functions.Queues
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/** What the app needs from Android and no package offers. See modules/phone/index.ts. */
class PhoneModule : Module() {
  private val context: Context get() = appContext.reactContext ?: throw Exceptions.ReactContextLost()
  private val activity get() = appContext.currentActivity ?: throw Exceptions.MissingActivity()
  private val lock by lazy { Lock(context.applicationContext) }

  override fun definition() = ModuleDefinition {
    Name("CommunityPhone")

    AsyncFunction("print") { title: String ->
      val screen = webView(activity.window.decorView) ?: throw IllegalStateException("There is no screen to print.")
      // Android waits for the person to choose a printer or a PDF.
      activity.getSystemService(PrintManager::class.java).print(title, screen.createPrintDocumentAdapter(title), null)
      Unit
    }.runOnQueue(Queues.MAIN)

    AsyncFunction("addToCalendar") { title: String, place: String, starts: Double, ends: Double, allDay: Boolean ->
      activity.startActivity(
        Intent(Intent.ACTION_INSERT, CalendarContract.Events.CONTENT_URI)
          .putExtra(CalendarContract.Events.TITLE, title)
          .putExtra(CalendarContract.Events.EVENT_LOCATION, place)
          .putExtra(CalendarContract.EXTRA_EVENT_BEGIN_TIME, starts.toLong())
          .putExtra(CalendarContract.EXTRA_EVENT_END_TIME, ends.toLong())
          .putExtra(CalendarContract.EXTRA_EVENT_ALL_DAY, allDay),
      )
    }.runOnQueue(Queues.MAIN)

    Function("state") { lock.state() }
    AsyncFunction("setCode") { code: String -> lock.setCode(code) }
    AsyncFunction("lock") { lock.lock(activity) }.runOnQueue(Queues.MAIN)
    AsyncFunction("leave") { code: String -> lock.leave(activity, code) }.runOnQueue(Queues.MAIN)
    AsyncFunction("release") { code: String -> lock.release(activity, code) }.runOnQueue(Queues.MAIN)
  }

  private fun webView(view: View): WebView? = when (view) {
    is WebView -> view
    is ViewGroup -> (0 until view.childCount).firstNotNullOfOrNull { webView(view.getChildAt(it)) }
    else -> null
  }
}
