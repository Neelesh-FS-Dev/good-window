import { Platform } from "react-native";
import * as SecureStore from "expo-secure-store";

// Native: the device keychain or keystore. Web: localStorage, because expo-secure-store has no web
// implementation. Web tokens are readable by any script on the page, so the web build is a preview
// for demos, not a production target.
export async function getToken(key: string): Promise<string | null> {
  if (Platform.OS === "web") return typeof localStorage === "undefined" ? null : localStorage.getItem(key);
  return SecureStore.getItemAsync(key);
}

export async function setToken(key: string, value: string): Promise<void> {
  if (Platform.OS === "web") {
    localStorage.setItem(key, value);
    return;
  }
  await SecureStore.setItemAsync(key, value);
}

export async function deleteToken(key: string): Promise<void> {
  if (Platform.OS === "web") {
    localStorage.removeItem(key);
    return;
  }
  await SecureStore.deleteItemAsync(key);
}
