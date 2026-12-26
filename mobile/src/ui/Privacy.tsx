// The Privacy screen (plans/mobile-app.md, Design 6): it only shows the
// plain-text sections from src/lib/privacy.ts, never their cites. The source
// link is the one outside page the app opens, and only on a tap (I2).
import { useState } from "react";
import { Linking, ScrollView, View } from "react-native";
import { PRIVACY, SOURCE_URL } from "../lib/privacy.ts";
import { Button, Card, H, LinkButton, Notice, Txt, s } from "./common.tsx";

export function Privacy({ onBack }: { onBack: () => void }) {
  const [failed, setFailed] = useState(false);
  const open = () => {
    setFailed(false);
    Linking.openURL(SOURCE_URL).catch(() => setFailed(true));
  };
  return (
    <ScrollView contentContainerStyle={s.page}>
      <View style={{ marginBottom: 12 }}>
        <LinkButton title="Back" onPress={onBack} onPage />
        <Txt tone="foot" bold size={24}>
          Privacy
        </Txt>
      </View>
      {PRIVACY.map((part) => (
        <Card key={part.heading}>
          <H>{part.heading}</H>
          {part.lines.map((line) => (
            <Txt key={line} selectable style={{ marginBottom: 6 }}>
              {line}
            </Txt>
          ))}
        </Card>
      ))}
      {failed && <Notice kind="error">This phone could not open the link.</Notice>}
      <Button title="Open the source code" onPress={open} />
      <LinkButton title="Back" onPress={onBack} onPage />
    </ScrollView>
  );
}
