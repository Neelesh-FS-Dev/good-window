import React from "react";
import { AbsoluteFill, Img, staticFile } from "remotion";
import { colors, fontFamily } from "./theme";
import { FontFaces } from "./components/Scene";

// Still image for the post: the app logo and the project name on the brand colour.
export const Thumbnail: React.FC = () => (
  <AbsoluteFill style={{ background: colors.primary, fontFamily, alignItems: "center", justifyContent: "center" }}>
    <FontFaces />
    <div style={{ display: "flex", alignItems: "center", gap: 64 }}>
      <Img
        src={staticFile("brand/icon.png")}
        style={{ width: 300, height: 300, borderRadius: 72, boxShadow: `0 0 0 10px ${colors.accent}` }}
      />
      <div style={{ color: colors.textOnPrimary, fontSize: 120, fontWeight: 800, letterSpacing: -3, lineHeight: 1 }}>
        Good
        <br />
        Window
      </div>
    </div>
  </AbsoluteFill>
);
