// The one place that reads the build setting. Expo puts EXPO_PUBLIC_ names
// into the bundle when it builds it; nothing secret may ever use that prefix.
import { baseCheck } from "./lib/config.ts";

export const BASE = baseCheck(process.env.EXPO_PUBLIC_API_URL);
