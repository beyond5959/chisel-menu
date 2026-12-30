import Foundation

func testLocalization() throws {
    let suite = "ChiselMenu.test." + UUID().uuidString
    let prefs = UserDefaults(suiteName:suite)!
    defer { prefs.removePersistentDomain(forName:suite) }
    precondition(AppLanguage.selected(in:prefs) == .system)
    for tag in ["zh","zh-Hans-CN","zh-Hant-TW","zh_HK"] {
        precondition(AppLanguage.system.resolved(preferences:[tag,"en"]) == .chinese)
    }
    for tags in [["en-US","zh-CN"],["en_GB"],["de-DE"],[]] {
        precondition(AppLanguage.system.resolved(preferences:tags) == .english)
    }
    precondition(AppLanguage.system.resolved(preferences:["fr-FR","zh-CN"]) == .chinese)
    for choice in [AppLanguage.english, .chinese] {
        choice.save(in:prefs)
        let saved = AppLanguage.selected(in:UserDefaults(suiteName:suite)!)
        precondition(saved == choice && saved.resolved(preferences:["en","zh"]) == choice)
    }
    AppLanguage.system.save(in:prefs)
    precondition(prefs.object(forKey:AppLanguage.preferenceKey) == nil)
    prefs.set("unsupported",forKey:AppLanguage.preferenceKey)
    precondition(AppLanguage.selected(in:prefs) == .system)

    let en = AppLanguage.english, zh = AppLanguage.chinese
    func table(_ lang: AppLanguage) throws -> [String:String] {
        let url = URL(fileURLWithPath:"Resources/\(lang.rawValue).lproj/Localizable.strings")
        let data = try Data(contentsOf:url)
        let strings = try PropertyListSerialization.propertyList(from:data,format:nil) as! [String:String]
        for (key,value) in strings {
            precondition(!value.isEmpty && lang.text(key) == value,"Incorrect bundle value: \(lang.rawValue) \(key)")
        }
        return strings
    }
    let primary = try table(en), secondary = try table(zh)
    precondition(!primary.isEmpty && primary.keys == secondary.keys)
    for (key,value) in primary {
        let translated = secondary[key]!
        for placeholder in ["%@", "{}"] {
            precondition(value.components(separatedBy:placeholder).count == translated.components(separatedBy:placeholder).count,
                         "Mismatched placeholders in \(key)")
        }
    }
    precondition(zh.text("action.add") == "添加隧道" && en.text("action.add") == "Add Tunnel")
    for language in [en, zh] {
        precondition(language.text("editor.nameHint").contains("TCP Demo"))
        precondition(language.text("ports.remoteHint").contains(Profile.defaultRemotePort))
        precondition(language.text("ports.localHint").contains("19000"))
        precondition(language.text("setup.scope").contains(Profile.defaultRemotePort))
        precondition(language.text("ports.preview",arguments:["127.0.0.1:19000","9000"]).hasSuffix("9000"))
    }
    for value in Array(primary.values) + Array(secondary.values) {
        precondition(value.range(of:"达梦|数据库|dameng|database",options:[.regularExpression,.caseInsensitive]) == nil)
    }
    let userName = "My tunnel %@ 100% / 示例"
    precondition(en.text("delete.title",arguments:[userName]) == "Delete “\(userName)”?")
    precondition(zh.text("ports.conflict",arguments:["19000",userName]).contains(userName))
    precondition(en.text("menu.summary",arguments:["2","3"]) == "2 / 3 connected")
    let status = Snapshot(state:.connected,latency:"12 ms",loaded:true)
    precondition(status.state.displayName(in:zh) == "已连接")
    precondition(status.state.displayName(in:en) == "Connected")
    precondition(status.state.displayName(in:zh) == "已连接")
    print("PASS: preferred languages, persistence, fallback, interpolation and \(primary.count) matching localized entries")
}
