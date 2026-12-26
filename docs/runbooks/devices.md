# Devices at the gates

A gate always works by hand. Nothing here is urgent for the people who are waiting.

## Connect a device

1. In the app: Devices, Add a device. It shows a code and an address, once. "Replace the device" makes a new code.
2. Enter both in the device, or in the program beside it. The code works for an hour.

To try it without a device:

```sh
cd backend
go run ./tools/device-simulator pair -code XXXXX-XXXXX -memory barrier.json
go run ./tools/device-simulator run -memory barrier.json                 # stop with Ctrl+C
go run ./tools/device-simulator run -memory barrier.json -broken jammed  # does not open
go run ./tools/device-simulator show -memory reader.json -card 04A39F77C1
```

The memory file holds the key of the simulated device. Do not commit it.

## A device does not work

| What the device gets, or the app shows | Cause |
|---|---|
| `401 DEVICE_UNKNOWN` | It was removed, or another device took its place. Make a new code |
| `409 CLOCK_WRONG` | Its clock is more than 5 minutes off. Turn on automatic time |
| `429 TOO_MANY_EVENTS` | More than 300 readings in a minute. It continues by itself; look for a stuck reader |
| `403 NOT_IN_USE` | Our staff closed the society, or devices are not in its plan any more. An account that is only late with its payment keeps its devices |
| Silent | No exchange for 10 minutes: power, network, or the program beside it |
| "The barrier did not answer" | The barrier was silent for the 15 seconds after the order |

What a device noticed and was told, and what came of it, is on its page in the app.
