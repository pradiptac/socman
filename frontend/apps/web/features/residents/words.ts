import type { IdentityCheck, Vehicle } from "@/lib/api/client";

export const documents: Record<IdentityCheck["document_type"], string> = {
  passport: "Passport",
  driving_licence: "Driving licence",
  national_identity: "National identity card",
  voter_card: "Voter card",
  other: "Other document",
};

export const vehicleKinds: Record<Vehicle["kind"], string> = {
  car: "Car",
  motorcycle: "Motorcycle or scooter",
  bicycle: "Bicycle",
  other: "Other",
};
