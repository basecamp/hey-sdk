package com.basecamp.hey.services

import com.basecamp.hey.FormSuccess
import com.basecamp.hey.HeyClient
import com.basecamp.hey.HeyException
import com.basecamp.hey.Method
import com.basecamp.hey.OperationInfo
import com.basecamp.hey.generated.Routes
import com.basecamp.hey.generated.models.Recording
import com.basecamp.hey.generated.models.UpdateTimeTrackPayload
import com.basecamp.hey.generated.models.UpdateTimeTrackRequestContent
import com.basecamp.hey.json
import com.basecamp.hey.submitForm
import com.basecamp.hey.writeInfo
import kotlin.time.Clock
import com.basecamp.hey.generated.services.TimeTracksService as GeneratedTimeTracksService

/**
 * Time tracks service with start and stop conveniences, the categories tracks are filed
 * under and the export on top of the generated surface (`start`, `update`, `getOngoing`,
 * ...). HEY serves no JSON endpoint for a category write or for the export, so those are
 * browser form posts and a file read.
 */
class TimeTracksService(client: HeyClient) : GeneratedTimeTracksService(client) {
    /**
     * Starts a time track: [start] with the one refusal it can meet named. A track already
     * running answers 409, which arrives as [HeyException.Conflict] carrying HEY's own
     * message, so a caller can branch on it. The rewording happens inside the operation, so
     * the hooks hear the failure the caller gets.
     */
    suspend fun startTracking(): Recording {
        val operation = client.operation(Routes.START_TIME_TRACK, emptyList())
        operation.quiet()
        return client.asOperation(operation.info) {
            try {
                client.send<Recording>(operation)
            } catch (error: HeyException) {
                if (error.httpStatus == 409) {
                    throw HeyException.Conflict(error.hint ?: "a time track is already running", requestId = error.requestId, body = error.body)
                }
                throw error
            }
        }
    }

    /** Stops the running time track by setting its end to now. */
    suspend fun stop(timeTrackId: Long) {
        stopAndFile(timeTrackId, null)
    }

    /**
     * Stops a time track and files it under a category in the one request, creating the
     * category if HEY has none by that name. It sends the same PUT [update] does, but
     * announces itself to the hooks as `StopTimeTrack`.
     */
    suspend fun stopAndFile(timeTrackId: Long, categoryTitle: String?) {
        val body = UpdateTimeTrackRequestContent(
            calendarTimeTrack = UpdateTimeTrackPayload(
                endsAt = Clock.System.now(),
                categoryTitle = categoryTitle?.takeIf { it.isNotEmpty() },
            ),
        )
        val operation = client.operation(Routes.UPDATE_TIME_TRACK, listOf(timeTrackId))
        operation.operationName("StopTimeTrack")
        operation.resourceId(timeTrackId)
        operation.json(body)
        client.sendUnit(operation)
    }

    /**
     * Adds a category to file tracks under. HEY answers it with a redirect to the categories,
     * `/calendar/time_tracks/categories`, which is the success.
     * Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards send a
     * write to an account page before it runs), is a [HeyException.Api] carrying the status and
     * request id, and is not followed.
     */
    suspend fun createCategory(title: String) {
        val operation = client.form(Method.POST, CATEGORIES)
        operation.info(writeInfo("TimeTracks", "CreateTimeTrackCategory", "category"))
        operation.form(listOf("category[title]" to title))
        client.submitForm(operation, FormSuccess.redirectsTo(CATEGORIES))
    }

    /**
     * Renames a category. HEY answers it with a redirect to the category,
     * `/calendar/time_tracks/categories/{categoryId}`, which is the success.
     * Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards send a
     * write to an account page before it runs), is a [HeyException.Api] carrying the status and
     * request id, and is not followed.
     */
    suspend fun updateCategory(categoryId: Long, title: String) {
        val operation = client.form(Method.PATCH, "$CATEGORIES/$categoryId")
        operation.info(writeInfo("TimeTracks", "UpdateTimeTrackCategory", "category", categoryId))
        operation.form(listOf("category[title]" to title))
        client.submitForm(operation, FormSuccess.redirectsTo("$CATEGORIES/$categoryId"))
    }

    /**
     * Removes a category. The tracks filed under it stay, uncategorized. HEY answers it with a
     * redirect to the categories, `/calendar/time_tracks/categories`, which is the success.
     * Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards send a
     * write to an account page before it runs), is a [HeyException.Api] carrying the status and
     * request id, and is not followed.
     */
    suspend fun deleteCategory(categoryId: Long) {
        val operation = client.form(Method.DELETE, "$CATEGORIES/$categoryId")
        operation.info(writeInfo("TimeTracks", "DeleteTimeTrackCategory", "category", categoryId))
        client.submitForm(operation, FormSuccess.redirectsTo(CATEGORIES))
    }

    /**
     * Every completed time track as CSV, newest first, under the columns Start, End,
     * Duration, Category and Notes. HEY streams this as a file rather than a document, from
     * the bare path.
     */
    suspend fun export(): ByteArray {
        val operation = client.request(Method.GET, "/calendar/time_tracks/exports")
        operation.info(OperationInfo(service = "TimeTracks", operation = "ExportTimeTracks", resourceType = "time_track", isMutation = false))
        operation.withoutJsonSuffix()
        operation.accept("text/csv")
        return client.execute(operation) { it.body }
    }
}

/** The time-track categories, where HEY sends a category it made or removed. */
private const val CATEGORIES = "/calendar/time_tracks/categories"
