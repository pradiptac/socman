package app.communityos.phone

import android.app.admin.DeviceAdminReceiver

/** Android wants a class for the owner of a phone. Everything it does is in [Lock]. */
class Owner : DeviceAdminReceiver()
