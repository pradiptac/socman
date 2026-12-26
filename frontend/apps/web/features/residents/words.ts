import type { IdentityCheck, Vehicle } from "@/lib/api/client";
import { t } from "@/lib/language";

export const documents: Record<IdentityCheck["document_type"], string> = {
  get passport() {
    return t("Passport");
  },
  get driving_licence() {
    return t("Driving licence");
  },
  get national_identity() {
    return t("National identity card");
  },
  get voter_card() {
    return t("Voter card");
  },
  get other() {
    return t("Other document");
  },
};

export const vehicleKinds: Record<Vehicle["kind"], string> = {
  get car() {
    return t("Car");
  },
  get motorcycle() {
    return t("Motorcycle or scooter");
  },
  get bicycle() {
    return t("Bicycle");
  },
  get other() {
    return t("Other");
  },
};
