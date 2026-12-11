#!/usr/bin/env bash
set -e

# ==============================================================================
# Pushly Mobile App - Build & Setup Script
# Cross-Platform React Native (iOS & Android) with Expo
# ==============================================================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

echo "============================================================"
echo "  PUSHLY APP - SETUP & BUILD SCRIPT"
echo "============================================================"

# Handle clean command early (before npm install / tsc)
if [ "$1" == "--clean" ] || [ "$1" == "clean" ]; then
    echo "Cleaning project, node_modules, and global caches..."
    rm -rf android ios .expo node_modules dist .metro-health-check*
    rm -rf "${TMPDIR:-/tmp}/metro-"* "${TMPDIR:-/tmp}/haste-map-"* 2>/dev/null || true
    npm cache clean --force 2>/dev/null || true
    rm -rf "$HOME/.gradle/caches" 2>/dev/null || true
    echo "Clean complete."
    exit 0
fi

if ! command -v node &> /dev/null; then
    echo "Error: Node.js is not installed."
    exit 1
fi
echo "Node.js detected: $(node -v)"

if ! command -v npm &> /dev/null; then
    echo "Error: npm is not installed."
    exit 1
fi
echo "npm detected: $(npm -v)"

# Install dependencies
echo "Installing project dependencies..."
npm install --legacy-peer-deps --no-fund

# Verify TypeScript compilation
echo "Running TypeScript type-check..."
npx tsc --noEmit || {
    echo "Warning: Type-checking had errors. Check logs above."
}

if [ -z "$1" ]; then
    echo ""
    echo "============================================================"
    echo "Setup complete! Choose how you want to run the app:"
    echo "============================================================"
    echo "1) Start Expo Dev Server:"
    echo "   ./build.sh --start"
    echo ""
    echo "2) Run on iOS Simulator (macOS + Xcode required):"
    echo "   ./build.sh --ios"
    echo ""
    echo "3) Run on Android Emulator (Android Studio required):"
    echo "   ./build.sh --android"
    echo ""
    echo "4) Build installable Android APK (for test/sideloading):"
    echo "   ./build.sh --apk"
    echo ""
    echo "5) Clean build caches, node_modules, and native projects:"
    echo "   ./build.sh --clean"
    echo "============================================================"
fi

configure_android_sdk() {
    if [ -z "$ANDROID_HOME" ]; then
        if [ -n "$ANDROID_SDK_ROOT" ] && [ -d "$ANDROID_SDK_ROOT" ]; then
            export ANDROID_HOME="$ANDROID_SDK_ROOT"
        elif [ -d "$HOME/Library/Android/sdk" ]; then
            export ANDROID_HOME="$HOME/Library/Android/sdk"
        elif [ -d "$HOME/Android/Sdk" ]; then
            export ANDROID_HOME="$HOME/Android/Sdk"
        elif [ -d "/usr/local/share/android-sdk" ]; then
            export ANDROID_HOME="/usr/local/share/android-sdk"
        fi
    fi

    if [ -n "$ANDROID_HOME" ] && [ -d "$ANDROID_HOME" ]; then
        echo "sdk.dir=$ANDROID_HOME" > android/local.properties
        echo "Android SDK configured: $ANDROID_HOME"
    elif [ ! -f "android/local.properties" ]; then
        echo "Error: Android SDK location not found. Install Android Studio or export ANDROID_HOME."
        exit 1
    fi
}

if [ "$1" == "--start" ] || [ "$1" == "start" ]; then
    npx expo start
elif [ "$1" == "--ios" ] || [ "$1" == "ios" ]; then
    npx expo start --ios
elif [ "$1" == "--android" ] || [ "$1" == "android" ]; then
    npx expo start --android
elif [ "$1" == "--apk" ] || [ "$1" == "apk" ] || [ "$1" == "--apk-release" ] || [ "$1" == "apk-release" ]; then
    echo "Clearing bundler, Babel, and Android cache..."
    rm -rf android node_modules/.cache .expo

    echo "Prebuilding Android native project..."
    CI=1 npx expo prebuild --platform android --no-install

    configure_android_sdk

    echo "Building standalone Android APK..."
    mkdir -p android/app/build/intermediates/sourcemaps/react/release
    (
        cd android
        ./gradlew assembleRelease --no-daemon
    )

    mkdir -p dist
    APK_SRC=$(find android/app/build/outputs/apk/release -name "*.apk" 2>/dev/null | head -n 1)
    if [ -z "$APK_SRC" ]; then
        APK_SRC=$(find android/app/build/outputs/apk -name "*.apk" 2>/dev/null | head -n 1)
    fi

    if [ -n "$APK_SRC" ]; then
        cp "$APK_SRC" dist/pushly-release.apk
        echo "Cleaning up Android build intermediates..."
        rm -rf android/app/build android/build android/.gradle node_modules/.cache .expo
        echo ""
        echo "============================================================"
        echo "Standalone APK Build Complete!"
        echo "Copied APK to: mobile/dist/pushly-release.apk"
        echo "============================================================"
    else
        echo "Warning: Build finished but no APK found."
    fi
fi
