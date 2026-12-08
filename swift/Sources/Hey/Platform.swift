import Foundation

/// Today where this machine is, as `YYYY-MM-DD`: the day a calendar write with no day named is
/// filed on, as the other SDKs file it.
func todayLocalDate() -> String {
    let formatter = DateFormatter()
    formatter.locale = Locale(identifier: "en_US_POSIX")
    // HEY has a model called Calendar, so Foundation's is named in full.
    formatter.calendar = Foundation.Calendar(identifier: .gregorian)
    formatter.timeZone = .current
    formatter.dateFormat = "yyyy-MM-dd"
    return formatter.string(from: Date())
}
