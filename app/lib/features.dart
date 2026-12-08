/// Feature flags: jo feature backend me abhi nahi, woh UI me "Coming soon" ([ComingSoonCard]) dikhta hai.
/// Backend aate hi yahan flag `true` karein (aur us feature ka asli data jodein).
/// Poori list aur kis backend kaam ka intezaar: docs/app-features.md.
///
/// Niyam: nakli/sample data kabhi asli jaisa nahi dikhta. Sample data sirf MOCK=true me.
library;

enum Feature {
  /// RHP summary (business, paise ka upyog, jokhim), English + Hindi.
  rhpSummary,

  /// Financial health: 3 saal revenue / profit / karz.
  financials,

  /// Checklist score ("7 me se X checks").
  checklistScore,

  /// Asli listing price / listing gain.
  listingGain,

  /// Doosre broker se lagaye IPO ka allotment (registrar se).
  otherBrokerAllotment,

  /// Server se push notifications (local "Remind me" reminders alag hain, woh chalte hain).
  pushNotifications,

  /// Hindi bhasha ka toggle.
  hindi,
}

const Map<Feature, bool> kFeatures = {
  Feature.rhpSummary: false,
  Feature.financials: false,
  Feature.checklistScore: false,
  Feature.listingGain: false,
  Feature.otherBrokerAllotment: false,
  Feature.pushNotifications: false,
  Feature.hindi: false,
};

bool isOn(Feature f) => kFeatures[f] ?? false;
