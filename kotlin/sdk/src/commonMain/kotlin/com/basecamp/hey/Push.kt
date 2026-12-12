package com.basecamp.hey

import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/**
 * What a push of HEY's carries, as HEY sends it in its APNs and FCM bodies: one map of string
 * fields, the same on every platform. APNs hands an app the map as the object under
 * `data.jsonBody` in the notification's user info, in the `observable` category ([APNS_DATA],
 * [APNS_FIELDS], [APNS_CATEGORY]); FCM hands it as JSON text under the one data key
 * [FCM_FIELDS], a name HEY has kept from an earlier push service.
 *
 * HEY sends two kinds: [NewMail], to the Email app, and [CalendarInvalidated], a silent push to
 * the Calendar app. [of] reads either from the map and
 * [ofJson] from FCM's text. An explicit `kind` selects the reader; an unknown kind reads as
 * null. Pushes from before the discriminator are recognized by their fields. Missing fields
 * or an id that is no number read as null too, so an app shows nothing for them.
 */
sealed interface HeyPush {
    /** The HEY identity the push is for, `identity_id`, which every push names. */
    val identityId: Long

    /**
     * New mail: whose it is, which [accountId] and [userId] of theirs, the thread [topicId] and
     * the message [postingId] it tells of, and what the alert shows. [title] is the thread's
     * name, "Re: " first for a reply; [body] is the writer and the message's opening words run
     * together; [expandedBody] is those opening words alone, at most 500 characters, and
     * [creatorName] the writer alone, so an app that draws its own notice shows them apart.
     * [url] opens the thread on HEY web; [avatarUrl] is the writer's avatar, or empty. [sound] is
     * the name HEY chose, `default` or a sound of its own. [postingId] is null where the notice
     * names no posting, which HEY sends as an empty string. [shared] says whether anybody but
     * the person has the thread, so an app offers Trash on the alert only where trashing asks
     * nothing; null where the push doesn't say, as older pushes don't, which an app reads as
     * shared.
     */
    data class NewMail(
        override val identityId: Long,
        val accountId: Long,
        val userId: Long,
        val topicId: Long,
        val postingId: Long?,
        val title: String,
        val body: String,
        val url: String,
        val avatarUrl: String,
        val creatorName: String,
        val expandedBody: String,
        val sound: String,
        val shared: Boolean? = null,
    ) : HeyPush

    /**
     * A calendar's events changed on the server, as HEY's `calendar_invalidated` push says: a
     * silent push (`content-available` on APNs, data alone on FCM) that names the [calendarId], so
     * the Calendar app syncs it before its next reminder is due.
     */
    data class CalendarInvalidated(
        override val identityId: Long,
        val calendarId: Long,
    ) : HeyPush

    companion object {
        /** The user-info key APNs puts the push's fields under, an object of strings. */
        const val APNS_DATA: String = "data"

        /** The key under [APNS_DATA] that holds the fields. */
        const val APNS_FIELDS: String = "jsonBody"

        /** The APNs category of every push of HEY's. */
        const val APNS_CATEGORY: String = "observable"

        /** The one FCM data key, whose value is the fields as JSON text. */
        const val FCM_FIELDS: String = "pinpoint.jsonBody"

        /**
         * The push [fields] carry, as HEY names them: a new mail's where they name a thread, a
         * calendar's where they name a calendar. An explicit kind must match its reader;
         * unfamiliar kinds are ignored. Null for any other map, one naming no identity,
         * or one whose ids are no numbers, an empty `posting_id` aside, which is no posting.
         */
        fun of(fields: Map<String, String>): HeyPush? {
            val kind = fields[KIND]
            if (kind != null && kind != NEW_MAIL && kind != CALENDAR_INVALIDATED) return null
            val identityId = fields[IDENTITY_ID]?.toLongOrNull() ?: return null
            val topicId = fields[TOPIC_ID]?.toLongOrNull()
            val calendarId = fields[CALENDAR_ID]?.toLongOrNull()
            return when {
                (kind == NEW_MAIL || kind == null && topicId != null) -> NewMail(
                    identityId = identityId,
                    accountId = fields[ACCOUNT_ID]?.toLongOrNull() ?: return null,
                    userId = fields[USER_ID]?.toLongOrNull() ?: return null,
                    topicId = topicId ?: return null,
                    postingId =
                        fields[POSTING_ID]?.takeIf { it.isNotEmpty() }?.let {
                            it.toLongOrNull() ?: return null
                        },
                    title = fields[TITLE].orEmpty(),
                    body = fields[BODY].orEmpty(),
                    url = fields[URL].orEmpty(),
                    avatarUrl = fields[AVATAR_URL].orEmpty(),
                    creatorName = fields[CREATOR_NAME].orEmpty(),
                    expandedBody = fields[EXPANDED_BODY].orEmpty(),
                    sound = fields[SOUND].orEmpty(),
                    shared = fields[SHARED]?.toBooleanStrictOrNull(),
                )
                (kind == CALENDAR_INVALIDATED || kind == null && calendarId != null) ->
                    CalendarInvalidated(identityId, calendarId ?: return null)
                else -> null
            }
        }

        /**
         * The push whose fields are [json], an object of strings as FCM delivers it under
         * [FCM_FIELDS]; null for text that is no such object, or for fields [of] reads as none of
         * HEY's.
         */
        fun ofJson(json: String): HeyPush? = fieldsOf(json)?.let(::of)

        /**
         * The fields [data] carries, FCM's data map, read through [FCM_FIELDS]; null with no such
         * key or a push [ofJson] reads as none of HEY's.
         */
        fun ofFcm(data: Map<String, String>): HeyPush? = data[FCM_FIELDS]?.let(::ofJson)

        private fun fieldsOf(json: String): Map<String, String>? =
            try {
                (heyJson.parseToJsonElement(json) as? JsonObject)
                    ?.takeUnless { KIND in it && (it[KIND] as? JsonPrimitive)?.isString != true }
                    ?.mapNotNull { (key, value) ->
                        (value as? JsonPrimitive)?.takeIf { it.isString }?.let { key to it.content }
                    }
                    ?.toMap()
            } catch (notJson: SerializationException) {
                null
            }

        // The keys as HEY writes them: a new mail's, with its notice's attributes, and a
        // calendar's.
        private const val KIND = "kind"
        private const val NEW_MAIL = "new_mail"
        private const val CALENDAR_INVALIDATED = "calendar_invalidated"
        private const val IDENTITY_ID = "identity_id"
        private const val ACCOUNT_ID = "account_id"
        private const val USER_ID = "user_id"
        private const val TOPIC_ID = "topic_id"
        private const val POSTING_ID = "posting_id"
        private const val CALENDAR_ID = "calendar_id"
        private const val TITLE = "title"
        private const val BODY = "body"
        private const val URL = "url"
        private const val AVATAR_URL = "avatar_url"
        private const val CREATOR_NAME = "creator_name"
        private const val EXPANDED_BODY = "expanded_body"
        private const val SOUND = "sound"
        private const val SHARED = "shared"
    }
}
