// Pods built by some dependencies still target iOS 9-11, which current Xcode rejects.
// This raises every Pod target to the app's minimum (15.1) during pod install.
const { withPodfile } = require("expo/config-plugins");

const MIN_IOS = "15.1";

module.exports = (config) =>
  withPodfile(config, (cfg) => {
    cfg.modResults.contents = cfg.modResults.contents.replace(
      /post_install do \|installer\|/,
      `post_install do |installer|
    installer.pods_project.targets.each do |t|
      t.build_configurations.each do |c|
        c.build_settings["IPHONEOS_DEPLOYMENT_TARGET"] = "${MIN_IOS}"
        # fmt 9 (bundled with RN 0.76) fails Xcode 27's consteval checks; use runtime format checks instead.
        defs = c.build_settings["GCC_PREPROCESSOR_DEFINITIONS"] || ["$(inherited)"]
        c.build_settings["GCC_PREPROCESSOR_DEFINITIONS"] = defs + ["FMT_CONSTEVAL="]
      end
    end`,
    );
    return cfg;
  });
