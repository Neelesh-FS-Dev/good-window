/* global jest */
// Reanimated runs on the UI thread; the mock keeps tests synchronous.
require("react-native-reanimated").setUpTests();
jest.mock("expo-secure-store", () => {
  const store = new Map();
  return {
    getItemAsync: async (k) => store.get(k) ?? null,
    setItemAsync: async (k, v) => void store.set(k, v),
    deleteItemAsync: async (k) => void store.delete(k),
  };
});
jest.mock("@react-native-async-storage/async-storage", () =>
  require("@react-native-async-storage/async-storage/jest/async-storage-mock"),
);
