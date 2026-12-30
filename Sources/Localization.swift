import Foundation

enum AppLanguage: String, CaseIterable {
    case system, chinese = "zh-Hans", english = "en"

    static let preferenceKey = "interfaceLanguage"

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

    func resolved(preferences: [String] = Locale.preferredLanguages) -> Self {
        guard self == .system else { return self }
        for tag in preferences {
            switch tag.prefix(while: { $0 != "-" && $0 != "_" }).lowercased() {
            case "zh": return .chinese
            case "en": return .english
            default: continue
            }
        }
        return .english
    }

    var name: String {
        switch self {
        case .system: return L("language.system")
        case .chinese: return "简体中文"
        case .english: return "English"
        }
    }

    // Select an explicit bundle so SwiftUI, AppKit and the CLI use the same language.
    private static let translations: [Self:Bundle] = {
        var bundles: [Self:Bundle] = [:]
        for language in allCases where language != .system {
            if let url = Bundle.main.url(forResource:language.rawValue,withExtension:"lproj") {
                bundles[language] = Bundle(url:url)
            }
        }
        return bundles
    }()

    func text(_ key: String, arguments: [String] = []) -> String {
        let bundle = Self.translations[resolved()] ?? Self.translations[.english] ?? .main
        let format = bundle.localizedString(forKey:key,value:nil,table:nil)
        return arguments.isEmpty ? format : String(format:format,arguments:arguments)
    }
}

// Formatting accepts strings only. Tunnel names, ports and paths are never format strings.
func L(_ key: String, _ arguments: String...) -> String {
    AppLanguage.selected().text(key,arguments:arguments)
}
