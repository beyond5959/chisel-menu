import AppKit

enum AppAppearance: String, CaseIterable {
    case system, light, dark

    static let preferenceKey = "interfaceAppearance"

    static func selected(in defaults: UserDefaults = .standard) -> Self {
        Self(rawValue:defaults.string(forKey:preferenceKey) ?? "") ?? .system
    }

    func save(in defaults: UserDefaults = .standard) {
        if self == .system {
            defaults.removeObject(forKey:Self.preferenceKey)
        } else {
            defaults.set(rawValue,forKey:Self.preferenceKey)
        }
    }

    var name: String { L("appearance." + rawValue) }

    var native: NSAppearance? {
        switch self {
        case .system: return nil
        case .light: return NSAppearance(named:.aqua)
        case .dark: return NSAppearance(named:.darkAqua)
        }
    }
}
