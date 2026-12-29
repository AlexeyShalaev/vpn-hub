import XCTest

/// Goes the way of a person: connects a hub by a link and looks at every screen. Started by
/// core/desktop/trial/simulator_darwin_test.go, which has the hub.
final class TrialTests: XCTestCase {
    private let app = XCUIApplication()
    private let given = ProcessInfo.processInfo.environment

    override func setUp() { continueAfterFailure = false }

    private func find(_ text: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label == %@ OR label BEGINSWITH %@", text, text + "\n")).firstMatch
    }

    @discardableResult
    private func look(_ text: String, _ limit: TimeInterval = 30, line: UInt = #line) -> XCUIElement {
        let element = find(text)
        if !element.waitForExistence(timeout: limit) {
            shot("missing")
            XCTFail("not on the screen: \(text)\n\(app.debugDescription)", line: line)
        }
        return element
    }

    private func tap(_ text: String, line: UInt = #line) {
        look(text, line: line).tap()
        sleep(1)
    }

    /// A slow simulator sometimes loses all the synthetic keys, also with the keyboard on the screen.
    private func enter(_ text: String, line: UInt = #line) {
        XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout: 30), "no keyboard", line: line)
        let field = app.descendants(matching: .any)
            .matching(NSPredicate(format: "value CONTAINS[c] %@", text)).firstMatch
        for turn in 1...3 {
            sleep(1)
            app.typeText(text)
            if field.waitForExistence(timeout: 5) { return }
            print("the keys were lost, turn \(turn)")
            shot("missing-\(turn)")
            // what a person would do; if this helps, the field had only looked ready
            app.descendants(matching: .any).matching(NSPredicate(format: "hasKeyboardFocus == 1")).firstMatch.tap()
        }
        XCTFail("the text is not in the field: \(text)", line: line)
    }

    private func shot(_ name: String) {
        guard let folder = given["SHOTS"] else { return }
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: "\(folder)/\(name).png"))
    }

    /// Swipes from the edge. A slow simulator stretches the swipe to ten seconds, and the screen returns to its place.
    private func back() {
        let title = app.staticTexts.firstMatch
        let before = title.exists ? title.label : ""
        for _ in 1...3 {
            app.coordinate(withNormalizedOffset: CGVector(dx: 0, dy: 0.5))
                .press(forDuration: 0.1, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)))
            sleep(1)
            if before.isEmpty || !title.exists || title.label != before { return }
            print("the swipe was lost")
        }
    }

    /// A question of iOS itself, such as the one about the camera.
    private func answerTheSystem(_ buttons: String...) {
        let system = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        for name in buttons {
            let button = system.buttons[name].firstMatch // iOS 27 lists it twice
            if button.waitForExistence(timeout: 4) { return button.tap() }
        }
    }

    private func start(_ language: String) {
        app.launchArguments = ["-AppleLanguages", "(\(language))", "-AppleLocale", language]
        app.launch()
    }

    func testTheWayOfAPerson() throws {
        let link = try XCTUnwrap(given["LINK"].flatMap(URL.init))
        start("en")
        look("Connect a hub", 90)
        shot("1-first-start")
        tap("Scan the code")
        answerTheSystem("Allow", "OK")
        sleep(2)
        shot("1-camera")
        back()
        look("Connect a hub")

        // the link opens an app that was closed
        app.terminate()
        XCUIDevice.shared.system.open(link)
        answerTheSystem("Open")
        look("Connect this hub?", 60)
        shot("2-link")
        back()
        look("Connect a hub")
        // and one that is open
        XCUIDevice.shared.system.open(link)
        answerTheSystem("Open")
        look("Connect this hub?")
        look("Мама")
        tap("Connect")
        look("The servers are ready")
        shot("3-servers-ready")
        tap("Continue")
        look("VPN is off")
        shot("4-off")

        tap("Settings")
        shot("5-settings")
        tap("The app")
        look("Theme")
        XCTAssertFalse(find("Update automatically").exists)
        back()
        tap("Help")
        tap("Check the connection")
        look("Амстердам")
        sleep(15)
        shot("6-check")
        back()
        back()
        tap("What goes where")
        look("Everything else")
        shot("7-what-goes-where")
        XCTAssertFalse(find("Apps").exists)
        tap("Sites as a list")
        tap("Add")
        enter("Python.org")
        tap("Add")
        look("python.org")
        back()
        back()
        back()

        // another language, and everything is still here
        app.terminate()
        start("ru")
        look("VPN выключен", 60)
        shot("8-ru-off")
        tap("Настройки")
        shot("8-ru-settings")
        tap("Подключение")
        tap("Способ подключения")
        tap("Хельсинки")
        look("Xray XHTTP")
        sleep(1)
        shot("8-ru-ways")
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.08)).tap()
        sleep(1)
        back()
        back()
        back()
        tap("Сменить город")
        look("Осло")
        shot("8-ru-servers")
        tap("Порядок")
        shot("8-ru-order")
        back()
        back()

        // a simulator has no VPN: the app has to say so and not to hang
        look("VPN выключен")
        tap("Включить VPN")
        sleep(4)
        answerTheSystem("Allow", "Разрешить")
        sleep(3)
        shot("9-the-switch")
        XCTAssertEqual(app.state, .runningForeground)
        look("Помогите мне", 5) // it is there only together with the reason

        // signing in on the page of the hub, and back
        tap("Сменить город")
        tap("Добавить хаб")
        tap("Ввести адрес хаба")
        enter(try XCTUnwrap(given["HUB"]))
        tap("Продолжить")
        tap("Войти через браузер")
        let safari = XCUIApplication(bundleIdentifier: "com.apple.mobilesafari")
        let allow = safari.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Allow this phone")).firstMatch
        for _ in 0..<3 { // the first start of Safari takes long on a busy machine, and the touch may be lost
            if allow.waitForExistence(timeout: 60) { break }
            shot("10-no-page")
            if app.state == .runningForeground { tap("Войти через браузер") }
        }
        XCTAssertTrue(allow.exists, "the page of the hub is not open")
        shot("10-safari")
        let open = safari.buttons.matching(NSPredicate(format: "label IN %@", ["Open", "Открыть"])).firstMatch
        for _ in 0..<3 { // Safari drops a touch that comes before it has drawn the page
            if allow.exists { allow.tap() } // gone when the app is still on its way to the screen
            if open.waitForExistence(timeout: 6) { open.tap() } else { answerTheSystem("Open", "Открыть") }
            if app.wait(for: .runningForeground, timeout: 30) { break }
        }
        look("Серверы готовы", 60)
        shot("10-back-in-the-app")
    }
}
