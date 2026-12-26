/// A day of the week, as HEY's identity preferences take and answer it. HEY takes the day as its
/// lowercased English name and answers it as an index the way it serves the identity: 0 is Sunday.
public enum Weekday: Int, Sendable, Equatable, CaseIterable {
    /// Sunday, HEY's 0.
    case sunday = 0
    /// Monday.
    case monday = 1
    /// Tuesday.
    case tuesday = 2
    /// Wednesday.
    case wednesday = 3
    /// Thursday.
    case thursday = 4
    /// Friday.
    case friday = 5
    /// Saturday.
    case saturday = 6

    /// The day as HEY's `first_week_day` parameter names it.
    public var wire: String {
        switch self {
        case .sunday: return "sunday"
        case .monday: return "monday"
        case .tuesday: return "tuesday"
        case .wednesday: return "wednesday"
        case .thursday: return "thursday"
        case .friday: return "friday"
        case .saturday: return "saturday"
        }
    }

    /// The day as HEY's identity numbers it, Sunday being 0.
    public var index: Int { rawValue }

    /// The day HEY's identity numbers `index`, or nil for a number that is not a day of the week.
    public static func fromIndex(_ index: Int) -> Weekday? {
        Weekday(rawValue: index)
    }
}

/// The clock HEY renders times on: the generated open enum ``TimeFormat``, with the reading a
/// caller's own input goes through.
extension TimeFormat {
    /// The format as HEY's identity names it.
    public var wire: String { rawValue }

    /// Reads a format a caller wrote, refusing one this SDK does not know: a caller asks for one
    /// of the clocks there are. What HEY answers is read as it is, known or not.
    ///
    /// - Throws: ``HeyError/usage(message:hint:)`` for anything else.
    public static func parse(_ source: String) throws -> TimeFormat {
        let format = TimeFormat(rawValue: source)
        guard format.isKnown else {
            throw HeyError.usage(message: "time format \"\(source)\" is neither \"twelve_hour\" nor \"twenty_four_hour\"")
        }
        return format
    }
}

/// The identity preferences HEY lets a client write, on top of the generated surface (`get`,
/// `getNavigation`, `updateDefaultSender`, `updateFirstWeekDay`, `updateTimeFormat`).
extension IdentityService {
    /// Chooses the address new mail is sent from: `contactId` names one of the identity's senders
    /// (`get`'s `senders`), and nil sends from the address last used, as Go's `UpdateDefaultSender`
    /// takes a nil id.
    ///
    /// HEY reads a null `contact_id` as "the last used address" and answers 400 when the key is
    /// missing, so nil goes out as `{"identity_default_sender":{"contact_id":null}}`, which the
    /// generated `updateDefaultSender(body:)` cannot spell: its `contactId` is an `Int`. It sends
    /// the same route, so a default sender the client remembered is forgotten just the same.
    public func setDefaultSender(_ contactId: Int?) async throws {
        var operation = try client.operation(Routes.updateDefaultSender, [])
        try operation.json(DefaultSenderChoice(contactId: contactId))
        try await client.sendVoid(operation)
    }

    /// Sets which day the identity's calendar weeks start on, and answers the day HEY stored. The
    /// write reaches every HEY client — web, mobile and this SDK read the same identity
    /// preference. A stored day that is not one is read inside the operation, so the hooks hear
    /// the failure the caller gets.
    ///
    /// - Throws: ``HeyError/api(message:httpStatus:retryable:detail:)`` when HEY answers a day
    ///   that is not a day of the week.
    public func setFirstWeekDay(_ day: Weekday) async throws -> Weekday {
        var operation = try client.operation(Routes.updateFirstWeekDay, [])
        try operation.json(UpdateFirstWeekDayRequestContent(identityPreference: FirstWeekDayParams(firstWeekDay: day.wire)))
        operation.quiet()
        let client = self.client
        let request = operation
        return try await client.asOperation(operation.info) {
            let stored = try await client.send(request, as: UpdateFirstWeekDayResponseContent.self)
            guard let weekday = Weekday.fromIndex(Int(stored.firstWeekDay)) else {
                throw HeyError.api(
                    message: "first week day \(stored.firstWeekDay) is not a day of the week", httpStatus: nil, retryable: false,
                    detail: ErrorDetail())
            }
            return weekday
        }
    }

    /// Sets whether HEY renders times on a 12-hour or a 24-hour clock, and answers the format HEY
    /// stored. ``TimeFormat`` is an open enum, so a format HEY stores that this SDK does not know
    /// yet comes back as it is (`isUnknown`, its `rawValue` as HEY wrote it) rather than failing
    /// the read, as Go's `UpdateTimeFormat` answers it. Only the two clocks can be set: any
    /// other format, one read back from HEY included, is refused before anything is sent.
    ///
    /// - Throws: ``HeyError/usage(message:hint:)`` for a format other than `.twelveHour` or
    ///   `.twentyFourHour`.
    public func setTimeFormat(_ format: TimeFormat) async throws -> TimeFormat {
        guard format == .twelveHour || format == .twentyFourHour else {
            throw HeyError.usage(message: "time format \(format.rawValue) is neither twelve_hour nor twenty_four_hour")
        }
        var operation = try client.operation(Routes.updateTimeFormat, [])
        try operation.json(UpdateTimeFormatRequestContent(twentyFourHourTimeFormat: format == .twentyFourHour))
        return try await client.send(operation, as: UpdateTimeFormatResponseContent.self).timeFormat
    }
}

/// `UpdateDefaultSender`'s body with the `contact_id` always written, `null` included: a
/// synthesized `Encodable` leaves a nil optional out, and HEY answers a missing key with a 400.
private struct DefaultSenderChoice: Encodable {
    let contactId: Int?

    private enum CodingKeys: String, CodingKey {
        case identityDefaultSender = "identity_default_sender"
        case contactId = "contact_id"
    }

    func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        var sender = container.nestedContainer(keyedBy: CodingKeys.self, forKey: .identityDefaultSender)
        if let contactId {
            try sender.encode(contactId, forKey: .contactId)
        } else {
            try sender.encodeNil(forKey: .contactId)
        }
    }
}
