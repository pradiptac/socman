import type { ReactNode } from "react";
import {
  ActivityIndicator,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from "react-native";

/** The colours of frontend/apps/web/app/globals.css. */
export const colours = {
  wall: "#f2f8f6",
  card: "#ffffff",
  ink: "#101a33",
  soft: "#55627a",
  line: "#7d8b9c",
  brand: "#047a55",
  red: "#c22a2f",
};

export function Page({
  title,
  hint,
  children,
}: {
  title: string;
  hint: string;
  children: ReactNode;
}) {
  return (
    <ScrollView
      style={styles.page}
      contentContainerStyle={styles.inside}
      keyboardShouldPersistTaps="handled"
    >
      <Text accessibilityRole="header" style={styles.title}>
        {title}
      </Text>
      <Text style={styles.text}>{hint}</Text>
      {children}
    </ScrollView>
  );
}

export function Press({
  words,
  onPress,
  quiet = false,
  busy = false,
}: {
  words: string;
  onPress: () => void;
  quiet?: boolean;
  busy?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ busy }}
      disabled={busy}
      onPress={onPress}
      style={({ pressed }) => [styles.button, quiet && styles.quiet, pressed && styles.pressed]}
    >
      {busy ? (
        <ActivityIndicator color={quiet ? colours.brand : colours.card} />
      ) : (
        <Text style={[styles.words, quiet && styles.quietWords]}>{words}</Text>
      )}
    </Pressable>
  );
}

export function CodeInput({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <View>
      <Text style={styles.label}>{label}</Text>
      <TextInput
        accessibilityLabel={label}
        style={styles.input}
        value={value}
        onChangeText={(text) => onChange(text.replace(/\D/g, ""))}
        keyboardType="number-pad"
        maxLength={12}
        secureTextEntry
        autoComplete="off"
      />
    </View>
  );
}

export const Problem = ({ children }: { children?: string }) =>
  children ? (
    <Text accessibilityRole="alert" accessibilityLiveRegion="polite" style={styles.problem}>
      {children}
    </Text>
  ) : null;

const styles = StyleSheet.create({
  page: { flex: 1, backgroundColor: colours.wall },
  inside: { padding: 24, paddingTop: 48, gap: 16, width: "100%", maxWidth: 560 },
  title: { color: colours.ink, fontSize: 28, fontWeight: "700" },
  text: { color: colours.ink, fontSize: 17, lineHeight: 25 },
  label: { color: colours.ink, fontSize: 17, fontWeight: "600", marginBottom: 6 },
  input: {
    minHeight: 56,
    borderWidth: 1,
    borderColor: colours.line,
    borderRadius: 10,
    paddingHorizontal: 14,
    fontSize: 24,
    color: colours.ink,
    backgroundColor: colours.card,
  },
  button: {
    minHeight: 56,
    borderRadius: 10,
    borderWidth: 1,
    borderColor: colours.brand,
    backgroundColor: colours.brand,
    alignItems: "center",
    justifyContent: "center",
    paddingHorizontal: 20,
    paddingVertical: 10,
  },
  quiet: { backgroundColor: colours.card },
  pressed: { opacity: 0.75 },
  words: { color: colours.card, fontSize: 18, fontWeight: "600", textAlign: "center" },
  quietWords: { color: colours.brand },
  problem: { color: colours.red, fontSize: 17, lineHeight: 25 },
});
