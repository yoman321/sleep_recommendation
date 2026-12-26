// Metro for the phone app (plans/mobile-app.md, Design 1): Expo's default,
// plus web's lib folder, which the app imports read only instead of copying.
// Metro tries the exact file name first, so web's "./api.ts" imports resolve.
const path = require("node:path");
const { getDefaultConfig } = require("expo/metro-config");

const config = getDefaultConfig(__dirname);
config.watchFolders = [...(config.watchFolders ?? []), path.resolve(__dirname, "../web/src/lib")];
module.exports = config;
