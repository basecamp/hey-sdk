// Generated from openapi.json and behavior-model.json. Do not edit.
import type { DownloadResponse, OperationInput, OperationResponse, RequestOptions, Transport } from '../protocol.js';

export const operationMetadata = {
  "GetAccountBilling": {
    "method": "GET",
    "path": "/accounts/{accountId}/billing.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateAccountCancellation": {
    "method": "POST",
    "path": "/accounts/{accountId}/cancellation.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "GetCatchall": {
    "method": "GET",
    "path": "/accounts/{accountId}/catchall.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ToggleCatchall": {
    "method": "PATCH",
    "path": "/accounts/{accountId}/catchall.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetClosedAccount": {
    "method": "GET",
    "path": "/accounts/{accountId}/closed.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateAccountDeletion": {
    "method": "POST",
    "path": "/accounts/{accountId}/deletion.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "DeleteExtenzion": {
    "method": "DELETE",
    "path": "/accounts/{accountId}/domains/extenzions/{extenzionId}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "extenzionId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListAccountExports": {
    "method": "GET",
    "path": "/accounts/{accountId}/exports.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateAccountExport": {
    "method": "POST",
    "path": "/accounts/{accountId}/exports.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "GetAccountExportDownload": {
    "method": "GET",
    "path": "/accounts/{accountId}/exports/{exportId}/download.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "exportId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetAccountFamily": {
    "method": "GET",
    "path": "/accounts/{accountId}/families.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateAccountFamilyInvitationAcceptance": {
    "method": "POST",
    "path": "/accounts/{accountId}/family_invitation_acceptances.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "GetAccountFamilyInvitation": {
    "method": "GET",
    "path": "/accounts/{accountId}/family_invitation_acceptances/new.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetAccountInvoice": {
    "method": "GET",
    "path": "/accounts/{accountId}/invoices/{invoiceId}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "invoiceId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetAccountPaidStatus": {
    "method": "GET",
    "path": "/accounts/{accountId}/paid_status.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "AdvancedSearch": {
    "method": "GET",
    "path": "/advanced_search.json",
    "parameters": [
      {
        "name": "q",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[from]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[to]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[subject]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[exact_phrase]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[required]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[any]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[none]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[date]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[in]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[label]",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "refine[attachment]",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetAdvancedSearchFilters": {
    "method": "GET",
    "path": "/advanced_search_filters.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListAddressableContacts": {
    "method": "GET",
    "path": "/autocompletable/contacts/addressable.json",
    "parameters": [
      {
        "name": "include_self",
        "in": "query",
        "required": false,
        "type": "boolean"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListBoxes": {
    "method": "GET",
    "path": "/boxes.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetBox": {
    "method": "GET",
    "path": "/boxes/{boxId}",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateBoxDesignation": {
    "method": "POST",
    "path": "/boxes/{boxId}/designations.json",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteBoxDesignation": {
    "method": "DELETE",
    "path": "/boxes/{boxId}/designations/{designationId}",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "designationId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetBoxGlance": {
    "method": "GET",
    "path": "/boxes/{boxId}/glance.json",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "RecordBoxGlance": {
    "method": "POST",
    "path": "/boxes/{boxId}/glance.json",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListBoxGroups": {
    "method": "GET",
    "path": "/boxes/{boxId}/groups.json",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateBoxGroup": {
    "method": "POST",
    "path": "/boxes/{boxId}/groups.json",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteBoxGroup": {
    "method": "DELETE",
    "path": "/boxes/{boxId}/groups/{groupId}",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "groupId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetBoxGroup": {
    "method": "GET",
    "path": "/boxes/{boxId}/groups/{groupId}",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "groupId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "MarkBoxSeen": {
    "method": "POST",
    "path": "/boxes/{boxId}/observation.json",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetBoxPostingChanges": {
    "method": "GET",
    "path": "/boxes/{boxId}/postings/changes.json",
    "parameters": [
      {
        "name": "boxId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "since",
        "in": "query",
        "required": true,
        "type": "string"
      },
      {
        "name": "v",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "per_page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count",
      "pageParameter": "page"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetBubblebox": {
    "method": "GET",
    "path": "/bubble_up.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateBulkReply": {
    "method": "POST",
    "path": "/bulk_replies.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "NewBulkReply": {
    "method": "GET",
    "path": "/bulk_replies/new.json",
    "parameters": [
      {
        "name": "posting_ids",
        "in": "query",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListAttendableContacts": {
    "method": "GET",
    "path": "/calendar/autocompletable/attendable_contacts.json",
    "parameters": [
      {
        "name": "include_self",
        "in": "query",
        "required": false,
        "type": "boolean"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListCalendarDays": {
    "method": "GET",
    "path": "/calendar/days.json",
    "parameters": [
      {
        "name": "starts_at",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetCalendarDay": {
    "method": "GET",
    "path": "/calendar/days/{day}",
    "parameters": [
      {
        "name": "day",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UncompleteHabit": {
    "method": "DELETE",
    "path": "/calendar/days/{day}/habits/{habitId}/completions",
    "parameters": [
      {
        "name": "day",
        "in": "path",
        "required": true,
        "type": "string"
      },
      {
        "name": "habitId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CompleteHabit": {
    "method": "POST",
    "path": "/calendar/days/{day}/habits/{habitId}/completions",
    "parameters": [
      {
        "name": "day",
        "in": "path",
        "required": true,
        "type": "string"
      },
      {
        "name": "habitId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetJournalEntry": {
    "method": "GET",
    "path": "/calendar/days/{day}/journal_entry",
    "parameters": [
      {
        "name": "day",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "emptyOn": [
      204
    ],
    "actingSender": false,
    "actingUser": false
  },
  "UpdateJournalEntry": {
    "method": "PATCH",
    "path": "/calendar/days/{day}/journal_entry",
    "parameters": [
      {
        "name": "day",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteCalendarEvent": {
    "method": "DELETE",
    "path": "/calendar/events/{eventId}",
    "parameters": [
      {
        "name": "eventId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteCalendarEventOccurrence": {
    "method": "DELETE",
    "path": "/calendar/events/{eventId}/occurrences/{occurrence}",
    "parameters": [
      {
        "name": "eventId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "occurrence",
        "in": "path",
        "required": true,
        "type": "string"
      },
      {
        "name": "apply_to_future",
        "in": "query",
        "required": false,
        "type": "boolean"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ReplyToCalendarEvent": {
    "method": "POST",
    "path": "/calendar/events/{eventId}/outbound_replies.json",
    "parameters": [
      {
        "name": "eventId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateHabit": {
    "method": "POST",
    "path": "/calendar/habits.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteHabit": {
    "method": "DELETE",
    "path": "/calendar/habits/{habitId}",
    "parameters": [
      {
        "name": "habitId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateHabit": {
    "method": "PATCH",
    "path": "/calendar/habits/{habitId}",
    "parameters": [
      {
        "name": "habitId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ResumeHabit": {
    "method": "DELETE",
    "path": "/calendar/habits/{habitId}/stop.json",
    "parameters": [
      {
        "name": "habitId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "StopHabit": {
    "method": "POST",
    "path": "/calendar/habits/{habitId}/stop.json",
    "parameters": [
      {
        "name": "habitId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateIcalFileUpload": {
    "method": "POST",
    "path": "/calendar/ical/file_uploads.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "UpdateFirstWeekDay": {
    "method": "PUT",
    "path": "/calendar/identity/first_week_day",
    "parameters": [],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListJournalEntries": {
    "method": "GET",
    "path": "/calendar/journal_entries",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "q",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetOngoingTimeTrack": {
    "method": "GET",
    "path": "/calendar/ongoing_time_track.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "emptyOn": [
      404
    ],
    "actingSender": false,
    "actingUser": false
  },
  "StartTimeTrack": {
    "method": "POST",
    "path": "/calendar/ongoing_time_track.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListTimeTracks": {
    "method": "GET",
    "path": "/calendar/time_tracks.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "category_id",
        "in": "query",
        "required": false,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateTimeTrack": {
    "method": "POST",
    "path": "/calendar/time_tracks.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListTimeTrackCategories": {
    "method": "GET",
    "path": "/calendar/time_tracks/categories.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteTimeTrack": {
    "method": "DELETE",
    "path": "/calendar/time_tracks/{timeTrackId}",
    "parameters": [
      {
        "name": "timeTrackId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateTimeTrack": {
    "method": "PUT",
    "path": "/calendar/time_tracks/{timeTrackId}",
    "parameters": [
      {
        "name": "timeTrackId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateCalendarTodo": {
    "method": "POST",
    "path": "/calendar/todos.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteCalendarTodo": {
    "method": "DELETE",
    "path": "/calendar/todos/{todoId}",
    "parameters": [
      {
        "name": "todoId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateCalendarTodo": {
    "method": "PATCH",
    "path": "/calendar/todos/{todoId}",
    "parameters": [
      {
        "name": "todoId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UncompleteCalendarTodo": {
    "method": "DELETE",
    "path": "/calendar/todos/{todoId}/completions",
    "parameters": [
      {
        "name": "todoId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CompleteCalendarTodo": {
    "method": "POST",
    "path": "/calendar/todos/{todoId}/completions",
    "parameters": [
      {
        "name": "todoId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListCalendarWeeks": {
    "method": "GET",
    "path": "/calendar/weeks.json",
    "parameters": [
      {
        "name": "starts_at",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "centered_at",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetCalendarWeek": {
    "method": "GET",
    "path": "/calendar/weeks/{week}",
    "parameters": [
      {
        "name": "week",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetCalendarYear": {
    "method": "GET",
    "path": "/calendar/years/{year}",
    "parameters": [
      {
        "name": "year",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListCalendars": {
    "method": "GET",
    "path": "/calendars.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetCalendarRecordings": {
    "method": "GET",
    "path": "/calendars/{calendarId}/recordings",
    "parameters": [
      {
        "name": "calendarId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "starts_on",
        "in": "query",
        "required": true,
        "type": "string"
      },
      {
        "name": "ends_on",
        "in": "query",
        "required": true,
        "type": "string"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "window"
    },
    "actingSender": false,
    "actingUser": false
  },
  "ToggleCalendar": {
    "method": "POST",
    "path": "/calendars/{calendarId}/toggle",
    "parameters": [
      {
        "name": "calendarId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetClearances": {
    "method": "GET",
    "path": "/clearances.json",
    "parameters": [
      {
        "name": "include_clearances",
        "in": "query",
        "required": false,
        "type": "boolean"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "BulkUpdateClearances": {
    "method": "PATCH",
    "path": "/clearances/bulk.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "PuntClearances": {
    "method": "POST",
    "path": "/clearances/punt.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateClearance": {
    "method": "PATCH",
    "path": "/clearances/{clearanceId}",
    "parameters": [
      {
        "name": "clearanceId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateClip": {
    "method": "POST",
    "path": "/clips",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "ListClips": {
    "method": "GET",
    "path": "/clips.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteClip": {
    "method": "DELETE",
    "path": "/clips/{clipId}",
    "parameters": [
      {
        "name": "clipId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateCollection": {
    "method": "POST",
    "path": "/collections",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "ListCollections": {
    "method": "GET",
    "path": "/collections.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteCollection": {
    "method": "DELETE",
    "path": "/collections/{collectionId}",
    "parameters": [
      {
        "name": "collectionId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetCollection": {
    "method": "GET",
    "path": "/collections/{collectionId}",
    "parameters": [
      {
        "name": "collectionId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateCollection": {
    "method": "PATCH",
    "path": "/collections/{collectionId}",
    "parameters": [
      {
        "name": "collectionId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListContacts": {
    "method": "GET",
    "path": "/contacts.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      },
      {
        "name": "q",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateContact": {
    "method": "POST",
    "path": "/contacts.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": true
  },
  "EraseScreenedOut": {
    "method": "DELETE",
    "path": "/contacts/denied.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetScreenedOutTopics": {
    "method": "GET",
    "path": "/contacts/denied.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetContactImport": {
    "method": "GET",
    "path": "/contacts/imports/{importId}",
    "parameters": [
      {
        "name": "importId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "HideContact": {
    "method": "DELETE",
    "path": "/contacts/{contactId}",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetContact": {
    "method": "GET",
    "path": "/contacts/{contactId}",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateContact": {
    "method": "PATCH",
    "path": "/contacts/{contactId}",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListContactAttachments": {
    "method": "GET",
    "path": "/contacts/{contactId}/attachments.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "UnbundleContact": {
    "method": "DELETE",
    "path": "/contacts/{contactId}/bundle.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "BundleContact": {
    "method": "POST",
    "path": "/contacts/{contactId}/bundle.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateContactClearance": {
    "method": "PATCH",
    "path": "/contacts/{contactId}/clearance.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListContactEmailsFrom": {
    "method": "GET",
    "path": "/contacts/{contactId}/every_from.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListContactEmailsTo": {
    "method": "GET",
    "path": "/contacts/{contactId}/every_to.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "MergeContacts": {
    "method": "POST",
    "path": "/contacts/{contactId}/merges.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "DeleteContactNote": {
    "method": "DELETE",
    "path": "/contacts/{contactId}/note.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetContactNote": {
    "method": "GET",
    "path": "/contacts/{contactId}/note.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateContactNote": {
    "method": "PATCH",
    "path": "/contacts/{contactId}/note.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateContactNoteTyping": {
    "method": "POST",
    "path": "/contacts/{contactId}/note/typing.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "RevealContact": {
    "method": "POST",
    "path": "/contacts/{contactId}/reveal.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteContactAvatar": {
    "method": "DELETE",
    "path": "/contacts/{contactId}/uploaded_avatar.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateContactAvatar": {
    "method": "PUT",
    "path": "/contacts/{contactId}/uploaded_avatar.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateContactUser": {
    "method": "PUT",
    "path": "/contacts/{contactId}/user",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetContactUser": {
    "method": "GET",
    "path": "/contacts/{contactId}/user.json",
    "parameters": [
      {
        "name": "contactId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateDevice": {
    "method": "POST",
    "path": "/devices.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "DestroyDevice": {
    "method": "DELETE",
    "path": "/devices/{deviceId}",
    "parameters": [
      {
        "name": "deviceId",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "actingSender": false,
    "actingUser": false
  },
  "UpdateDevice": {
    "method": "PATCH",
    "path": "/devices/{deviceId}",
    "parameters": [
      {
        "name": "deviceId",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "ListDomainAttachments": {
    "method": "GET",
    "path": "/domains/{domainId}/attachments.json",
    "parameters": [
      {
        "name": "domainId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListDrafts": {
    "method": "GET",
    "path": "/entries/drafts.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteAllDrafts": {
    "method": "DELETE",
    "path": "/entries/drafts/all.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteDraft": {
    "method": "DELETE",
    "path": "/entries/drafts/{entryId}",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "NewEntryForward": {
    "method": "GET",
    "path": "/entries/{entryId}/forwards/new.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListEntryIcalEvents": {
    "method": "GET",
    "path": "/entries/{entryId}/ical_events.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "recently_selected_calendar_id",
        "in": "query",
        "required": false,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "ReplyToEntryIcalEvent": {
    "method": "POST",
    "path": "/entries/{entryId}/ical_events/{icalEventId}/outbound_replies.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "icalEventId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "SyncEntryIcalEvent": {
    "method": "POST",
    "path": "/entries/{entryId}/ical_events/{icalEventId}/sync.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "icalEventId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "calendar_id",
        "in": "query",
        "required": false,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "SendEntryAgain": {
    "method": "POST",
    "path": "/entries/{entryId}/redelivery.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "CreateReply": {
    "method": "POST",
    "path": "/entries/{entryId}/replies.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "lenientSuccess": true,
    "noRedirect": true,
    "actingSender": true,
    "actingUser": false
  },
  "NewEntryReply": {
    "method": "GET",
    "path": "/entries/{entryId}/replies/new.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "RestoreEntry": {
    "method": "PUT",
    "path": "/entries/{entryId}/status/active.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "MarkEntrySpam": {
    "method": "PUT",
    "path": "/entries/{entryId}/status/spam.json",
    "parameters": [
      {
        "name": "entryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetFeedbox": {
    "method": "GET",
    "path": "/feedbox.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateFolder": {
    "method": "POST",
    "path": "/folders",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "GetFolder": {
    "method": "GET",
    "path": "/folders/{folderId}",
    "parameters": [
      {
        "name": "folderId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetIdentity": {
    "method": "GET",
    "path": "/identity.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateAutoTimeZone": {
    "method": "PUT",
    "path": "/identity/auto_time_zone",
    "parameters": [],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateDefaultSender": {
    "method": "PUT",
    "path": "/identity/default_sender",
    "parameters": [],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateTimeFormat": {
    "method": "PUT",
    "path": "/identity/time_format",
    "parameters": [],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateUndoSend": {
    "method": "PUT",
    "path": "/identity/undo_send",
    "parameters": [],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetImbox": {
    "method": "GET",
    "path": "/imbox.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetImboxSeen": {
    "method": "GET",
    "path": "/imbox/seen.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateMessage": {
    "method": "POST",
    "path": "/messages.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "lenientSuccess": true,
    "noRedirect": true,
    "actingSender": true,
    "actingUser": false
  },
  "DeleteMessage": {
    "method": "DELETE",
    "path": "/messages/{messageId}",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetMessage": {
    "method": "GET",
    "path": "/messages/{messageId}",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateMessage": {
    "method": "PUT",
    "path": "/messages/{messageId}",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "lenientSuccess": true,
    "noRedirect": true,
    "actingSender": true,
    "actingUser": false
  },
  "ListMessageAttachments": {
    "method": "GET",
    "path": "/messages/{messageId}/attachments",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetMessageAttachment": {
    "method": "GET",
    "path": "/messages/{messageId}/attachments/{attachment}",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "attachment",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetMessageAttachmentPage": {
    "method": "GET",
    "path": "/messages/{messageId}/attachments/{attachment}/pages/{page}",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "attachment",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetMessageEdit": {
    "method": "GET",
    "path": "/messages/{messageId}/edit.json",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DownloadMessageOriginal": {
    "method": "GET",
    "path": "/messages/{messageId}/original",
    "parameters": [
      {
        "name": "messageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "download": "message/rfc822",
    "actingSender": false,
    "actingUser": false
  },
  "ListContactGroups": {
    "method": "GET",
    "path": "/my/accounts/{accountId}/contact_groups.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateContactGroup": {
    "method": "POST",
    "path": "/my/accounts/{accountId}/contact_groups.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteContactGroup": {
    "method": "DELETE",
    "path": "/my/accounts/{accountId}/contact_groups/{contactGroupId}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "contactGroupId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetContactGroup": {
    "method": "GET",
    "path": "/my/accounts/{accountId}/contact_groups/{contactGroupId}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "contactGroupId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateContactGroup": {
    "method": "PUT",
    "path": "/my/accounts/{accountId}/contact_groups/{contactGroupId}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "contactGroupId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListContactGroupContacts": {
    "method": "GET",
    "path": "/my/accounts/{accountId}/contact_groups/{contactGroupId}/contacts.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "contactGroupId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListPublications": {
    "method": "GET",
    "path": "/my/accounts/{accountId}/publications.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeletePublication": {
    "method": "DELETE",
    "path": "/my/accounts/{accountId}/publications/{publicationId}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "publicationId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListRecyclables": {
    "method": "GET",
    "path": "/my/accounts/{accountId}/recyclables.json",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteRecycler": {
    "method": "DELETE",
    "path": "/my/accounts/{accountId}/recyclables/{recyclableSgid}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "recyclableSgid",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateRecycler": {
    "method": "PUT",
    "path": "/my/accounts/{accountId}/recyclables/{recyclableSgid}",
    "parameters": [
      {
        "name": "accountId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "recyclableSgid",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListAutoResponders": {
    "method": "GET",
    "path": "/my/auto_responders.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetMyClearances": {
    "method": "GET",
    "path": "/my/clearances.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateMyClearance": {
    "method": "PATCH",
    "path": "/my/clearances/{clearanceId}",
    "parameters": [
      {
        "name": "clearanceId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListInboundRedeliveries": {
    "method": "GET",
    "path": "/my/inbound_redeliveries.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteInboundRedelivery": {
    "method": "DELETE",
    "path": "/my/inbound_redeliveries/{inboundRedeliveryId}",
    "parameters": [
      {
        "name": "inboundRedeliveryId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetNavigation": {
    "method": "GET",
    "path": "/my/navigation.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListNotificationBells": {
    "method": "GET",
    "path": "/my/notification_bells.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "DisableNotificationBell": {
    "method": "DELETE",
    "path": "/my/notification_bells/{notifiableSgid}",
    "parameters": [
      {
        "name": "notifiableSgid",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "EnableNotificationBell": {
    "method": "PUT",
    "path": "/my/notification_bells/{notifiableSgid}",
    "parameters": [
      {
        "name": "notifiableSgid",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "ToggleNotificationBell": {
    "method": "POST",
    "path": "/my/notification_bells/{notifiableSgid}/toggle",
    "parameters": [
      {
        "name": "notifiableSgid",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "LeaveSpamCorps": {
    "method": "DELETE",
    "path": "/my/spam_spotter.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "JoinSpamCorps": {
    "method": "POST",
    "path": "/my/spam_spotter.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateAutoResponder": {
    "method": "PUT",
    "path": "/my/users/{userId}/auto_responder",
    "parameters": [
      {
        "name": "userId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetAutoResponder": {
    "method": "GET",
    "path": "/my/users/{userId}/auto_responder.json",
    "parameters": [
      {
        "name": "userId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "RevokeToken": {
    "method": "DELETE",
    "path": "/oauth/tokens.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "unsigned": true,
    "noRedirect": true,
    "oauthErrors": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateToken": {
    "method": "POST",
    "path": "/oauth/tokens.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 1,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": []
    },
    "unsigned": true,
    "noRedirect": true,
    "oauthErrors": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetTrailbox": {
    "method": "GET",
    "path": "/paper_trail.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "RemovePostingsFromBoxGroup": {
    "method": "DELETE",
    "path": "/postings/box_groups.json",
    "parameters": [
      {
        "name": "posting_ids",
        "in": "query",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "AddPostingsToBoxGroup": {
    "method": "POST",
    "path": "/postings/box_groups.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CancelPostingsBubbleUp": {
    "method": "DELETE",
    "path": "/postings/bubble_up.json",
    "parameters": [
      {
        "name": "posting_ids",
        "in": "query",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "SchedulePostingsBubbleUp": {
    "method": "POST",
    "path": "/postings/bubble_up.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "BubbleUpPostingsNow": {
    "method": "POST",
    "path": "/postings/bulk_bubble_up_now.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UnfilePostings": {
    "method": "DELETE",
    "path": "/postings/filings.json",
    "parameters": [
      {
        "name": "posting_ids",
        "in": "query",
        "required": true,
        "type": "string"
      },
      {
        "name": "folder_id",
        "in": "query",
        "required": false,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "FilePostings": {
    "method": "POST",
    "path": "/postings/filings.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateFolderForPostings": {
    "method": "POST",
    "path": "/postings/folders.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "MovePostings": {
    "method": "POST",
    "path": "/postings/moves.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UnmutePostings": {
    "method": "DELETE",
    "path": "/postings/mutings.json",
    "parameters": [
      {
        "name": "posting_ids",
        "in": "query",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "MutePostings": {
    "method": "POST",
    "path": "/postings/mutings.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "MarkPostingsSeen": {
    "method": "POST",
    "path": "/postings/seen.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "MarkPostingsSpam": {
    "method": "POST",
    "path": "/postings/spam.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "TrashPostings": {
    "method": "POST",
    "path": "/postings/trash.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "MarkPostingsUnseen": {
    "method": "POST",
    "path": "/postings/unseen.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetBundleUnseenPostings": {
    "method": "GET",
    "path": "/postings/{postingId}/bundles/unseen.json",
    "parameters": [
      {
        "name": "postingId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateDirectUpload": {
    "method": "POST",
    "path": "/rails/active_storage/direct_uploads.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "actingSender": false,
    "actingUser": false
  },
  "GetLaterbox": {
    "method": "GET",
    "path": "/reply_later.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateSudoSession": {
    "method": "POST",
    "path": "/sessions/sudo.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetAsidebox": {
    "method": "GET",
    "path": "/set_aside.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateSnippet": {
    "method": "POST",
    "path": "/snippets",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "ListSnippets": {
    "method": "GET",
    "path": "/snippets.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteSnippet": {
    "method": "DELETE",
    "path": "/snippets/{snippetId}",
    "parameters": [
      {
        "name": "snippetId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "UpdateSnippet": {
    "method": "PATCH",
    "path": "/snippets/{snippetId}",
    "parameters": [
      {
        "name": "snippetId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "ListStickies": {
    "method": "GET",
    "path": "/stickies.json",
    "parameters": [
      {
        "name": "limit",
        "in": "query",
        "required": false,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateSticky": {
    "method": "POST",
    "path": "/stickies.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "MoveSticky": {
    "method": "POST",
    "path": "/stickies/moves.json",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteSticky": {
    "method": "DELETE",
    "path": "/stickies/{stickyId}",
    "parameters": [
      {
        "name": "stickyId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateSticky": {
    "method": "PATCH",
    "path": "/stickies/{stickyId}",
    "parameters": [
      {
        "name": "stickyId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetStorefrontLocation": {
    "method": "GET",
    "path": "/storefront/users/{userId}/location.json",
    "parameters": [
      {
        "name": "userId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetEverythingTopics": {
    "method": "GET",
    "path": "/topics/everything.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetTopicNettings": {
    "method": "GET",
    "path": "/topics/nettings.json",
    "parameters": [
      {
        "name": "after",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetSentTopics": {
    "method": "GET",
    "path": "/topics/sent.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetSpamTopics": {
    "method": "GET",
    "path": "/topics/spam.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "EmptySpam": {
    "method": "DELETE",
    "path": "/topics/spam/all.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetTrashTopics": {
    "method": "GET",
    "path": "/topics/trash.json",
    "parameters": [
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "EmptyTrash": {
    "method": "DELETE",
    "path": "/topics/trash/all.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetTopic": {
    "method": "GET",
    "path": "/topics/{topicId}",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "RenameTopic": {
    "method": "PATCH",
    "path": "/topics/{topicId}",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "DeleteTopicCollecting": {
    "method": "DELETE",
    "path": "/topics/{topicId}/collecting",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "collection_id",
        "in": "query",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateTopicCollecting": {
    "method": "POST",
    "path": "/topics/{topicId}/collecting",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "collection_id",
        "in": "query",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateTopicComment": {
    "method": "POST",
    "path": "/topics/{topicId}/comments.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetTopicCommentAudience": {
    "method": "GET",
    "path": "/topics/{topicId}/comments/new.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetTopicEntries": {
    "method": "GET",
    "path": "/topics/{topicId}/entries",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link",
      "totalCountHeader": "X-Total-Count"
    },
    "actingSender": false,
    "actingUser": false
  },
  "MoveTopic": {
    "method": "POST",
    "path": "/topics/{topicId}/moves.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DisableTopicNotificationBell": {
    "method": "DELETE",
    "path": "/topics/{topicId}/notification_bell",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetTopicNotificationBell": {
    "method": "GET",
    "path": "/topics/{topicId}/notification_bell",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "EnableTopicNotificationBell": {
    "method": "POST",
    "path": "/topics/{topicId}/notification_bell",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetTopicPublication": {
    "method": "GET",
    "path": "/topics/{topicId}/publication.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteSpamTopic": {
    "method": "POST",
    "path": "/topics/{topicId}/spam_deletion.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "RestoreTopic": {
    "method": "PUT",
    "path": "/topics/{topicId}/status/active.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "MarkTopicHam": {
    "method": "PUT",
    "path": "/topics/{topicId}/status/ham.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "TrashTopic": {
    "method": "PUT",
    "path": "/topics/{topicId}/status/trashed.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "confirm_destroy",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 2,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UndoTopicSend": {
    "method": "POST",
    "path": "/topics/{topicId}/undo_send.json",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "retry": {
      "maxAttempts": 1,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": []
    },
    "actingSender": false,
    "actingUser": false
  },
  "ListTopicWorkflows": {
    "method": "GET",
    "path": "/topics/{topicId}/workflows",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteWorkflowStaging": {
    "method": "DELETE",
    "path": "/topics/{topicId}/workflows/{workflowId}/stagings",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "MoveWorkflowStaging": {
    "method": "PATCH",
    "path": "/topics/{topicId}/workflows/{workflowId}/stagings",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateWorkflowStaging": {
    "method": "POST",
    "path": "/topics/{topicId}/workflows/{workflowId}/stagings",
    "parameters": [
      {
        "name": "topicId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "ListWorkflows": {
    "method": "GET",
    "path": "/workflows",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "CreateWorkflow": {
    "method": "POST",
    "path": "/workflows",
    "parameters": [],
    "bodyRequired": true,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "DeleteWorkflow": {
    "method": "DELETE",
    "path": "/workflows/{workflowId}",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetWorkflow": {
    "method": "GET",
    "path": "/workflows/{workflowId}",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateWorkflow": {
    "method": "PATCH",
    "path": "/workflows/{workflowId}",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "MoveWorkflowStage": {
    "method": "POST",
    "path": "/workflows/{workflowId}/stage_moves",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateWorkflowStage": {
    "method": "POST",
    "path": "/workflows/{workflowId}/stages",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "DeleteWorkflowStage": {
    "method": "DELETE",
    "path": "/workflows/{workflowId}/stages/{stageId}",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "stageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetWorkflowStage": {
    "method": "GET",
    "path": "/workflows/{workflowId}/stages/{stageId}",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "stageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateWorkflowStage": {
    "method": "PATCH",
    "path": "/workflows/{workflowId}/stages/{stageId}",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "stageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "RepositionWorkflowStaging": {
    "method": "POST",
    "path": "/workflows/{workflowId}/stages/{stageId}/staging_moves",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "stageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": true,
    "safe": true,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "ClearWorkflowStage": {
    "method": "DELETE",
    "path": "/workflows/{workflowId}/stages/{stageId}/stagings/destroy_all",
    "parameters": [
      {
        "name": "workflowId",
        "in": "path",
        "required": true,
        "type": "integer"
      },
      {
        "name": "stageId",
        "in": "path",
        "required": true,
        "type": "integer"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "ListWorldLists": {
    "method": "GET",
    "path": "/world/lists.json",
    "parameters": [],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "GetWorldList": {
    "method": "GET",
    "path": "/world/lists/{listId}",
    "parameters": [
      {
        "name": "listId",
        "in": "path",
        "required": true,
        "type": "string"
      },
      {
        "name": "page",
        "in": "query",
        "required": false,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "pagination": {
      "style": "link"
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteWorldPost": {
    "method": "DELETE",
    "path": "/world/posts/{postToken}",
    "parameters": [
      {
        "name": "postToken",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetWorldPost": {
    "method": "GET",
    "path": "/world/posts/{postToken}",
    "parameters": [
      {
        "name": "postToken",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "UpdateWorldPost": {
    "method": "PATCH",
    "path": "/world/posts/{postToken}",
    "parameters": [
      {
        "name": "postToken",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": true,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "GetWorldPostEdit": {
    "method": "GET",
    "path": "/world/posts/{postToken}/edit.json",
    "parameters": [
      {
        "name": "postToken",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "retry": {
      "maxAttempts": 3,
      "baseDelayMs": 1000,
      "backoff": "exponential",
      "retryOn": [
        429,
        503
      ]
    },
    "actingSender": false,
    "actingUser": false
  },
  "DeleteWorldPostPin": {
    "method": "DELETE",
    "path": "/world/posts/{postToken}/pins.json",
    "parameters": [
      {
        "name": "postToken",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": true,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  },
  "CreateWorldPostPin": {
    "method": "POST",
    "path": "/world/posts/{postToken}/pins.json",
    "parameters": [
      {
        "name": "postToken",
        "in": "path",
        "required": true,
        "type": "string"
      }
    ],
    "bodyRequired": false,
    "safe": false,
    "noRedirect": true,
    "actingSender": false,
    "actingUser": false
  }
} as const;
export type OperationName = keyof typeof operationMetadata;

/** The operations that can reach people outside the mailbox (behavior-model.json's open_world): never resent, never probed for. Internal: not part of an operation's metadata. */
export const openWorldOperations: ReadonlySet<OperationName> = new Set<OperationName>([
  "CreateAccountFamilyInvitationAcceptance",
  "CreateBulkReply",
  "CreateMessage",
  "CreateReply",
  "CreateWorldPostPin",
  "DeleteCalendarEvent",
  "DeleteCalendarEventOccurrence",
  "DeleteWorldPost",
  "DeleteWorldPostPin",
  "MarkEntrySpam",
  "MarkTopicHam",
  "ReplyToCalendarEvent",
  "ReplyToEntryIcalEvent",
  "RestoreEntry",
  "RestoreTopic",
  "SendEntryAgain",
  "UpdateAutoResponder",
  "UpdateMessage",
  "UpdateWorldPost"
]);

export class GeneratedOperations {
  constructor(protected transport: Transport) {}
  /** The plan an account is on, as haystack's billing page shows it: the subscription, the
   * card on file, HEY for Families, the invoices and the web pages a change of any of them is
   * made on. Account owner, in sudo; Queenbee is asked for the invoices. */
  getAccountBilling(input: OperationInput<"GetAccountBilling">, options?: RequestOptions): Promise<OperationResponse<"GetAccountBilling">> {
    return this.transport.execute("GetAccountBilling", input, options);
  }

  /** Close the account, as HEY web's cancellation page does; it answers 204. Account owner, in
   * sudo. A paid account whose HEY renewal is running is a 409 {"error": "renewal_active"} with
   * nothing written: that renewal is canceled on the web first, at GetAccountBilling's
   * urls.renewal. Never retried. */
  createAccountCancellation(input: OperationInput<"CreateAccountCancellation">, options?: RequestOptions): Promise<OperationResponse<"CreateAccountCancellation">> {
    return this.transport.execute("CreateAccountCancellation", input, options);
  }

  /** Get whether an account's Catch-all is on (Accounts::CatchallsController#show). Only the
   * account's owner can read it, and only on an account that can have one (on its own domain)
   * or that still has one on; anyone else is refused with a 403. */
  getCatchall(input: OperationInput<"GetCatchall">, options?: RequestOptions): Promise<OperationResponse<"GetCatchall">> {
    return this.transport.execute("GetCatchall", input, options);
  }

  /** Flip an account's Catch-all, exactly as HEY web's toggle does, answering its state after
   * (Accounts::CatchallsController#update). Owner-only, and turning it on needs an account on its
   * own domain; both are refused with a 403. Turning it off hides what it caught until it is
   * turned back on; HEY deletes caught mail 90 days on. */
  toggleCatchall(input: OperationInput<"ToggleCatchall">, options?: RequestOptions): Promise<OperationResponse<"ToggleCatchall">> {
    return this.transport.execute("ToggleCatchall", input, options);
  }

  /** A closed account, as HEY's closed page shows it: when it and its backups are deleted,
   * whether it may be deleted now, and the web pages it is reopened and forwarded from. Any
   * user of a closed account; an open one is redirected. */
  getClosedAccount(input: OperationInput<"GetClosedAccount">, options?: RequestOptions): Promise<OperationResponse<"GetClosedAccount">> {
    return this.transport.execute("GetClosedAccount", input, options);
  }

  /** Delete the account for good, as HEY's deletion page does, and end the session; it answers
   * 204. The account's owner (403 otherwise). An open account is closed first, which needs
   * sudo (a 403 {"error": "sudo_required"} asks for it) and cancels a running card renewal;
   * a closed one needs neither. A `confirmation_phrase` other than "DELETE" is a 422
   * {"error": "confirmation_phrase"}, and an account HEY will not delete yet a 403. HEY answers
   * JSON only to a HEY-Native app; any other client is redirected, and only a closed account
   * is deleted. Never retried. */
  createAccountDeletion(input: OperationInput<"CreateAccountDeletion">, options?: RequestOptions): Promise<OperationResponse<"CreateAccountDeletion">> {
    return this.transport.execute("CreateAccountDeletion", input, options);
  }

  /** Delete an extenzion. The id is the extenzion's contact id, the one its app_url
   * carries. Answers 204; forbidden when the caller cannot edit the extenzion. */
  deleteExtenzion(input: OperationInput<"DeleteExtenzion">, options?: RequestOptions): Promise<OperationResponse<"DeleteExtenzion">> {
    return this.transport.execute("DeleteExtenzion", input, options);
  }

  /** The person's own exports of the account that have not expired, newest first, and the
   * kinds being exported now. Any user of the account, in sudo: a 403
   * {"error": "sudo_required"} asks for it, and a token that cannot enter sudo is a plain 403. */
  listAccountExports(input: OperationInput<"ListAccountExports">, options?: RequestOptions): Promise<OperationResponse<"ListAccountExports">> {
    return this.transport.execute("ListAccountExports", input, options);
  }

  /** Start an export of one kind, which HEY prepares in the background and emails the person
   * about when it is ready, and answer it 201. Where one of that kind is still pending or
   * processing, HEY starts no second and answers 409 {"error": "..."} with the sentence the web
   * shows. Any user of the account, in sudo, as ListAccountExports. A kind HEY does not export
   * is a 400. Never retried. */
  createAccountExport(input: OperationInput<"CreateAccountExport">, options?: RequestOptions): Promise<OperationResponse<"CreateAccountExport">> {
    return this.transport.execute("CreateAccountExport", input, options);
  }

  /** Where a processed export is downloaded: a signed storage address good for 24 hours,
   * which whoever holds it downloads the export with. HEY answers JSON only to a HEY-Native
   * app; for one, an expired export is a 410 {"error": "expired"}, and one whose file is gone
   * or that is not the person's a 404. Any other client is redirected to the file itself,
   * which this operation does not follow: the 3xx is an error carrying its status, rather than
   * a download of the whole archive into a decoder that expects JSON. */
  getAccountExportDownload(input: OperationInput<"GetAccountExportDownload">, options?: RequestOptions): Promise<OperationResponse<"GetAccountExportDownload">> {
    return this.transport.execute("GetAccountExportDownload", input, options);
  }

  /** The account's HEY for Families plan: whether this account organizes it, who is in it and
   * who is invited, and how many places are left. A HEY-Native app is answered 404 for an
   * account in no family; any other client is redirected to the page that starts one. A
   * refusal of the account (not subscribed, or a HEY for Domains account) is a 403
   * {"error": "..."} for a HEY-Native app and a redirect for anyone else. */
  getAccountFamily(input: OperationInput<"GetAccountFamily">, options?: RequestOptions): Promise<OperationResponse<"GetAccountFamily">> {
    return this.transport.execute("GetAccountFamily", input, options);
  }

  /** Accept the account's HEY for Families invitation, the one GetAccountFamilyInvitation read,
   * as HEY's acceptance page does: the account joins the family, a closed one is reopened, and
   * the organizer is emailed. It answers 204. HEY answers JSON only to a HEY-Native app; for
   * one, an `invitation_id` other than the account's invitation is a 409
   * {"error": "invitation_id"} with nothing written, a refusal a 422 whose error is the
   * sentence the web shows (an App Store subscription to cancel first, say), and an account
   * with no invitation a 404. Any other client is redirected. Never retried. */
  createAccountFamilyInvitationAcceptance(input: OperationInput<"CreateAccountFamilyInvitationAcceptance">, options?: RequestOptions): Promise<OperationResponse<"CreateAccountFamilyInvitationAcceptance">> {
    return this.transport.execute("CreateAccountFamilyInvitationAcceptance", input, options);
  }

  /** The HEY for Families invitation waiting on the account, as HEY's acceptance page shows it:
   * who sent it, whether joining ends what this account pays for itself, and the app store
   * still renewing it. Any user of the account. For a HEY-Native app an account with no
   * invitation is a 404; any other client is redirected to the billing page. */
  getAccountFamilyInvitation(input: OperationInput<"GetAccountFamilyInvitation">, options?: RequestOptions): Promise<OperationResponse<"GetAccountFamilyInvitation">> {
    return this.transport.execute("GetAccountFamilyInvitation", input, options);
  }

  /** Where an invoice is read: the signed Queenbee address haystack's invoice page redirects to.
   * Account owner; no sudo. */
  getAccountInvoice(input: OperationInput<"GetAccountInvoice">, options?: RequestOptions): Promise<OperationResponse<"GetAccountInvoice">> {
    return this.transport.execute("GetAccountInvoice", input, options);
  }

  /** Who bills the account and until when, as the apps' billing screens show it, read from
   * what HEY last heard from billing and never waiting on it. The account's owner alone (403
   * otherwise); a closed account answers too, but a deleted or suspended one is a 404. No sudo. */
  getAccountPaidStatus(input: OperationInput<"GetAccountPaidStatus">, options?: RequestOptions): Promise<OperationResponse<"GetAccountPaidStatus">> {
    return this.transport.execute("GetAccountPaidStatus", input, options);
  }

  /** Get the options the advanced search refine form offers.
   *
   * Advanced search: message matches grouped by topic as the search page shows them —
   * the topic, its posting id, and the matching entries as summaries (no bodies; read a
   * message with GetMessage). Refinements are the same query parameters the page uses.
   * The next page, if any, is a Link header. */
  advancedSearch(input: OperationInput<"AdvancedSearch"> = {}, options?: RequestOptions): Promise<OperationResponse<"AdvancedSearch">> {
    return this.transport.execute("AdvancedSearch", input, options);
  }

  /** The advanced search refine form's options: boxes, date ranges, labels and attachment kinds. */
  getAdvancedSearchFilters(input: OperationInput<"GetAdvancedSearchFilters"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetAdvancedSearchFilters">> {
    return this.transport.execute("GetAdvancedSearchFilters", input, options);
  }

  /** The recipients HEY suggests in a composer's To, Cc and Bcc fields: the
   * contacts the identity recently addressed, then every other contact by name,
   * then "Everyone at …" for each active account with a domain, then the
   * identity's contact groups. Order is HEY's and is meaningful.
   *
   * Each row is a bare array of strings, `[value, label]` or
   * `[value, label, detail]`: `value` is one address for a contact, or the
   * comma-joined addresses of an account's people or a group's members; `label`
   * is the name to show (the address itself when there is no name); `detail` is
   * "@domain" for an account and "Contact group with N people" for a group.
   * An account with nobody but the identity on it (unless `include_self` is
   * true) and a group with no members still get a row, with an empty `value`. */
  listAddressableContacts(input: OperationInput<"ListAddressableContacts"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListAddressableContacts">> {
    return this.transport.execute("ListAddressableContacts", input, options);
  }

  /** List all boxes */
  listBoxes(input: OperationInput<"ListBoxes"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListBoxes">> {
    return this.transport.execute("ListBoxes", input, options);
  }

  /** Get a specific box */
  getBox(input: OperationInput<"GetBox">, options?: RequestOptions): Promise<OperationResponse<"GetBox">> {
    return this.transport.execute("GetBox", input, options);
  }

  /** Designate a contact to a box, so everything they send lands there */
  createBoxDesignation(input: OperationInput<"CreateBoxDesignation">, options?: RequestOptions): Promise<OperationResponse<"CreateBoxDesignation">> {
    return this.transport.execute("CreateBoxDesignation", input, options);
  }

  /** Remove a designation from a box. The id is the designation's, not the contact's. */
  deleteBoxDesignation(input: OperationInput<"DeleteBoxDesignation">, options?: RequestOptions): Promise<OperationResponse<"DeleteBoxDesignation">> {
    return this.transport.execute("DeleteBoxDesignation", input, options);
  }

  /** When The Feed or Paper Trail was last glanced at, for the account the request is narrowed
   * to: the moment its "New since you last visited" line stands at, null if never. `description`
   * is that line's words. Any other box, or a demo account's, answers 404. */
  getBoxGlance(input: OperationInput<"GetBoxGlance">, options?: RequestOptions): Promise<OperationResponse<"GetBoxGlance">> {
    return this.transport.execute("GetBoxGlance", input, options);
  }

  /** Record a glance at The Feed or Paper Trail, as each visit does on the web, for the account
   * the request is narrowed to: the line moves to just after the box's newest posting (never
   * past the start of this second), and a box with no postings is left as it is. 204 with no
   * body; any other box, or a demo account's, answers 404. */
  recordBoxGlance(input: OperationInput<"RecordBoxGlance">, options?: RequestOptions): Promise<OperationResponse<"RecordBoxGlance">> {
    return this.transport.execute("RecordBoxGlance", input, options);
  }

  /** List the Set Aside groups in a box */
  listBoxGroups(input: OperationInput<"ListBoxGroups">, options?: RequestOptions): Promise<OperationResponse<"ListBoxGroups">> {
    return this.transport.execute("ListBoxGroups", input, options);
  }

  /** Create a Set Aside group out of a selection of postings.
   *
   * This endpoint does not split a comma-joined posting_ids string — send an array. */
  createBoxGroup(input: OperationInput<"CreateBoxGroup">, options?: RequestOptions): Promise<OperationResponse<"CreateBoxGroup">> {
    return this.transport.execute("CreateBoxGroup", input, options);
  }

  /** Break up a Set Aside group, moving its postings back to Previously Seen */
  deleteBoxGroup(input: OperationInput<"DeleteBoxGroup">, options?: RequestOptions): Promise<OperationResponse<"DeleteBoxGroup">> {
    return this.transport.execute("DeleteBoxGroup", input, options);
  }

  /** Read one Set Aside group with the postings in it.
   *
   * The postings are paged like a folder's: newest observed first, 30 to a page, with the
   * next page in the Link header and the total in X-Total-Count. */
  getBoxGroup(input: OperationInput<"GetBoxGroup">, options?: RequestOptions): Promise<OperationResponse<"GetBoxGroup">> {
    return this.transport.execute("GetBoxGroup", input, options);
  }

  /** Mark everything in a box as seen. The work is queued, so the effect is eventually consistent. */
  markBoxSeen(input: OperationInput<"MarkBoxSeen">, options?: RequestOptions): Promise<OperationResponse<"MarkBoxSeen">> {
    return this.transport.execute("MarkBoxSeen", input, options);
  }

  /** Read what changed among a box's postings since a point in time.
   *
   * This is the incremental sync feed the mail clients follow rather than re-reading a
   * box. `since` is an ISO 8601 timestamp with milliseconds and is exclusive, and `v` is
   * the client's contract version — the server answers 409 when the caller is too far
   * behind for an increment to carry the difference, which means read the box in full
   * instead. A box's own `posting_changes_url` carries the `since` and `v` to start from,
   * and the `Link` header names the next page while one remains and the next `since`
   * cursor on the last page. */
  getBoxPostingChanges(input: OperationInput<"GetBoxPostingChanges">, options?: RequestOptions): Promise<OperationResponse<"GetBoxPostingChanges">> {
    return this.transport.execute("GetBoxPostingChanges", input, options);
  }

  /** Get the Bubble Up box */
  getBubblebox(input: OperationInput<"GetBubblebox"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetBubblebox">> {
    return this.transport.execute("GetBubblebox", input, options);
  }

  /** Send one reply to every entry. Answers what was sent, not the replies themselves:
   * delivery is queued, and delayed while undo is still possible. */
  createBulkReply(input: OperationInput<"CreateBulkReply">, options?: RequestOptions): Promise<OperationResponse<"CreateBulkReply">> {
    return this.transport.execute("CreateBulkReply", input, options);
  }

  /** Work out which entries a bulk reply would answer. HEY replies to the last replyable
   * entry of each thread, skipping threads with no reply address, so the postings you hold
   * are not the entries you send to — this resolves them. */
  newBulkReply(input: OperationInput<"NewBulkReply">, options?: RequestOptions): Promise<OperationResponse<"NewBulkReply">> {
    return this.transport.execute("NewBulkReply", input, options);
  }

  /** The people a calendar event's attendee field suggests: every approved contact the identity
   * can reach, by name, without the identity's own addresses unless `include_self` is true. Each
   * row is a bare array of two strings, `[email_address, name]`; `name` is the address itself
   * when the contact has no name. */
  listAttendableContacts(input: OperationInput<"ListAttendableContacts"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListAttendableContacts">> {
    return this.transport.execute("ListAttendableContacts", input, options);
  }

  /** List the days from a date onwards. The server picks how many, so this is a window
   * rather than a page: read the next one by asking from the last day's date. */
  listCalendarDays(input: OperationInput<"ListCalendarDays"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListCalendarDays">> {
    return this.transport.execute("ListCalendarDays", input, options);
  }

  /** Get one day */
  getCalendarDay(input: OperationInput<"GetCalendarDay">, options?: RequestOptions): Promise<OperationResponse<"GetCalendarDay">> {
    return this.transport.execute("GetCalendarDay", input, options);
  }

  /** Uncomplete a habit for a day */
  uncompleteHabit(input: OperationInput<"UncompleteHabit">, options?: RequestOptions): Promise<OperationResponse<"UncompleteHabit">> {
    return this.transport.execute("UncompleteHabit", input, options);
  }

  /** Complete a habit for a day */
  completeHabit(input: OperationInput<"CompleteHabit">, options?: RequestOptions): Promise<OperationResponse<"CompleteHabit">> {
    return this.transport.execute("CompleteHabit", input, options);
  }

  /** Get journal entry for a day. A day with no entry answers 204 and no body, which every
   * SDK reads as no result (nil, None, null or undefined) rather than an error. */
  getJournalEntry(input: OperationInput<"GetJournalEntry">, options?: RequestOptions): Promise<OperationResponse<"GetJournalEntry">> {
    return this.transport.execute("GetJournalEntry", input, options);
  }

  /** Update the journal entry for a day: writes it, creating it if the day has none, and
   * answers the entry as a recording. Empty content removes the entry instead, and HEY then
   * answers 204 with no body — which is not this shape, so send that through the SDK's own
   * journal wrapper rather than here. */
  updateJournalEntry(input: OperationInput<"UpdateJournalEntry">, options?: RequestOptions): Promise<OperationResponse<"UpdateJournalEntry">> {
    return this.transport.execute("UpdateJournalEntry", input, options);
  }

  /** Delete a calendar event, cancelling it for every attendee. Answers 204. */
  deleteCalendarEvent(input: OperationInput<"DeleteCalendarEvent">, options?: RequestOptions): Promise<OperationResponse<"DeleteCalendarEvent">> {
    return this.transport.execute("DeleteCalendarEvent", input, options);
  }

  /** Delete one day of a repeating event, or that day and every one after it.
   * Answers 204. A single day becomes an exception in the series' schedule; with
   * apply_to_future the series is truncated at the day before, or destroyed if this
   * was its first day. */
  deleteCalendarEventOccurrence(input: OperationInput<"DeleteCalendarEventOccurrence">, options?: RequestOptions): Promise<OperationResponse<"DeleteCalendarEventOccurrence">> {
    return this.transport.execute("DeleteCalendarEventOccurrence", input, options);
  }

  /** Reply to an event on the person's calendar that they were invited to (RSVP). accepted,
   * tentative and declined mail the organizer the answer; needs_action and delegated record
   * the person's attendance without mailing anyone. A decline on a calendar nobody else is on
   * deletes the event; on a shared one the decline is recorded and the event stays. 404 for an
   * event not on the person's calendars, 422 for a status that is none of these or a sender
   * address that is not the person's, 400 without calendar_event_outbound_reply. A scoped
   * token needs send, as well as read.
   *
   * HEY answers a reply with a redirect and no body, 302 or 303: to the event,
   * /calendar/events/{eventId}, or to the calendar, /calendar/events, when a decline deleted
   * the event. HEY answers with other redirects when it recorded nothing: to the family
   * reactivation page when the account's family organizer has to reactivate it. So this
   * follows no redirect, and a 3xx is an error carrying its status; only a redirect to the
   * event or the calendar is the reply. The Go, Rust, Kotlin and Swift conveniences read the
   * Location and answer the reply or an error that says it was not made; TypeScript's error
   * carries the Location for a redirect on the API's origin, which calendarEventReplied
   * reads.
   *
   * Open-world: it mails the organizer. Not resent after a failure, as no open-world write is. */
  replyToCalendarEvent(input: OperationInput<"ReplyToCalendarEvent">, options?: RequestOptions): Promise<OperationResponse<"ReplyToCalendarEvent">> {
    return this.transport.execute("ReplyToCalendarEvent", input, options);
  }

  /** Start a new habit. Answers the created habit as a recording. */
  createHabit(input: OperationInput<"CreateHabit">, options?: RequestOptions): Promise<OperationResponse<"CreateHabit">> {
    return this.transport.execute("CreateHabit", input, options);
  }

  /** Delete a habit. habitId is the recording's id. */
  deleteHabit(input: OperationInput<"DeleteHabit">, options?: RequestOptions): Promise<OperationResponse<"DeleteHabit">> {
    return this.transport.execute("DeleteHabit", input, options);
  }

  /** Edit a habit. habitId is the recording's id. */
  updateHabit(input: OperationInput<"UpdateHabit">, options?: RequestOptions): Promise<OperationResponse<"UpdateHabit">> {
    return this.transport.execute("UpdateHabit", input, options);
  }

  /** Resume a paused habit */
  resumeHabit(input: OperationInput<"ResumeHabit">, options?: RequestOptions): Promise<OperationResponse<"ResumeHabit">> {
    return this.transport.execute("ResumeHabit", input, options);
  }

  /** Pause a habit, so it stops appearing on the calendar */
  stopHabit(input: OperationInput<"StopHabit">, options?: RequestOptions): Promise<OperationResponse<"StopHabit">> {
    return this.transport.execute("StopHabit", input, options);
  }

  /** Import a calendar file into one of the person's own calendars: `ical_file` is the signed id
   * of a direct upload of a `text/calendar` file. HEY imports it in the background, so the events
   * arrive as the import makes them. 404 for a calendar that is not the person's or one that
   * mirrors a feed, 422 for a file that is empty or not `text/calendar`, 400 without
   * calendar_ical_upload_file.
   *
   * HEY answers an import with a redirect and no body, to the calendar's weeks, /calendar/weeks.
   * It answers with other redirects when it imported nothing: to the family reactivation page
   * when the account's family organizer has to reactivate it. So this follows no redirect, and a
   * 3xx is an error carrying its status; only a redirect to /calendar/weeks is the import. The
   * Go, Rust, Kotlin and Swift conveniences read the Location and answer the import or an error
   * that says it was not made; TypeScript's error carries the Location for a redirect on the
   * API's origin, which icalFileImported reads. */
  createIcalFileUpload(input: OperationInput<"CreateIcalFileUpload">, options?: RequestOptions): Promise<OperationResponse<"CreateIcalFileUpload">> {
    return this.transport.execute("CreateIcalFileUpload", input, options);
  }

  /** Set which day the identity's calendar weeks start on. Answers the stored
   * preference. The write reaches every HEY client — web, mobile and this SDK
   * read the same identity preference. */
  updateFirstWeekDay(input: OperationInput<"UpdateFirstWeekDay">, options?: RequestOptions): Promise<OperationResponse<"UpdateFirstWeekDay">> {
    return this.transport.execute("UpdateFirstWeekDay", input, options);
  }

  /** List journal entries newest first. The next page, if any, is a Link header.
   * Pass q to search journal entry content. */
  listJournalEntries(input: OperationInput<"ListJournalEntries"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListJournalEntries">> {
    return this.transport.execute("ListJournalEntries", input, options);
  }

  /** Get the ongoing time track (404 = no active track; see ADR-004) */
  getOngoingTimeTrack(input: OperationInput<"GetOngoingTimeTrack"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetOngoingTimeTrack">> {
    return this.transport.execute("GetOngoingTimeTrack", input, options);
  }

  /** Start a new time track. Takes no body: haystack's
   * Calendar::OngoingTimeTracksController#create ignores request parameters and
   * starts a track with defaults; use UpdateTimeTrack to set notes and category_title,
   * which also stops the track. */
  startTimeTrack(input: OperationInput<"StartTimeTrack"> = {}, options?: RequestOptions): Promise<OperationResponse<"StartTimeTrack">> {
    return this.transport.execute("StartTimeTrack", input, options);
  }

  /** List tracked time — completed tracks only, newest-ended first.
   *
   * A running track is not here; read that with GetOngoingTimeTrack. The next page, if
   * any, is a Link header, and the last page carries none, so a nil Link is the end of
   * the list rather than an error.
   *
   * category_id narrows the list to one category and 404s if the calendar has no
   * category by that id.
   *
   * The calendar's categories come back alongside the tracks, so showing or applying the
   * filter does not need ListTimeTrackCategories as well. */
  listTimeTracks(input: OperationInput<"ListTimeTracks"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListTimeTracks">> {
    return this.transport.execute("ListTimeTracks", input, options);
  }

  /** Record a finished stretch of time.
   *
   * JSON callers send the fields flat; Rails wraps them into calendar_time_track itself. */
  createTimeTrack(input: OperationInput<"CreateTimeTrack">, options?: RequestOptions): Promise<OperationResponse<"CreateTimeTrack">> {
    return this.transport.execute("CreateTimeTrack", input, options);
  }

  /** List the calendar's time track categories, alphabetically */
  listTimeTrackCategories(input: OperationInput<"ListTimeTrackCategories"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListTimeTrackCategories">> {
    return this.transport.execute("ListTimeTrackCategories", input, options);
  }

  /** Delete a time track. The id is the recording's. */
  deleteTimeTrack(input: OperationInput<"DeleteTimeTrack">, options?: RequestOptions): Promise<OperationResponse<"DeleteTimeTrack">> {
    return this.transport.execute("DeleteTimeTrack", input, options);
  }

  /** Update a time track (stop by setting ends_at to current time).
   *
   * Every update completes the track, whether or not ends_at is sent, so this cannot
   * be used to adjust a running track: it stops it.
   *
   * Only the fields sent are written, so a partial update leaves the rest of the track
   * alone. A starts_at or ends_at the server cannot parse is a 400, not a 422. */
  updateTimeTrack(input: OperationInput<"UpdateTimeTrack">, options?: RequestOptions): Promise<OperationResponse<"UpdateTimeTrack">> {
    return this.transport.execute("UpdateTimeTrack", input, options);
  }

  /** Create a calendar to-do */
  createCalendarTodo(input: OperationInput<"CreateCalendarTodo">, options?: RequestOptions): Promise<OperationResponse<"CreateCalendarTodo">> {
    return this.transport.execute("CreateCalendarTodo", input, options);
  }

  /** Delete a calendar to-do */
  deleteCalendarTodo(input: OperationInput<"DeleteCalendarTodo">, options?: RequestOptions): Promise<OperationResponse<"DeleteCalendarTodo">> {
    return this.transport.execute("DeleteCalendarTodo", input, options);
  }

  /** Edit a calendar to-do. todoId is the recording's id, and every field of the payload
   * is optional: haystack's `wrap_parameters` accepts title, focused and starts_at, and
   * changes only what is sent. */
  updateCalendarTodo(input: OperationInput<"UpdateCalendarTodo">, options?: RequestOptions): Promise<OperationResponse<"UpdateCalendarTodo">> {
    return this.transport.execute("UpdateCalendarTodo", input, options);
  }

  /** Uncomplete a calendar to-do */
  uncompleteCalendarTodo(input: OperationInput<"UncompleteCalendarTodo">, options?: RequestOptions): Promise<OperationResponse<"UncompleteCalendarTodo">> {
    return this.transport.execute("UncompleteCalendarTodo", input, options);
  }

  /** Complete a calendar to-do */
  completeCalendarTodo(input: OperationInput<"CompleteCalendarTodo">, options?: RequestOptions): Promise<OperationResponse<"CompleteCalendarTodo">> {
    return this.transport.execute("CompleteCalendarTodo", input, options);
  }

  /** List the weeks around a date — nine of them, centered on it. */
  listCalendarWeeks(input: OperationInput<"ListCalendarWeeks"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListCalendarWeeks">> {
    return this.transport.execute("ListCalendarWeeks", input, options);
  }

  /** Get one week */
  getCalendarWeek(input: OperationInput<"GetCalendarWeek">, options?: RequestOptions): Promise<OperationResponse<"GetCalendarWeek">> {
    return this.transport.execute("GetCalendarWeek", input, options);
  }

  /** Get one year as the grid it is drawn as */
  getCalendarYear(input: OperationInput<"GetCalendarYear">, options?: RequestOptions): Promise<OperationResponse<"GetCalendarYear">> {
    return this.transport.execute("GetCalendarYear", input, options);
  }

  /** List calendars */
  listCalendars(input: OperationInput<"ListCalendars"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListCalendars">> {
    return this.transport.execute("ListCalendars", input, options);
  }

  /** Get recordings for a calendar */
  getCalendarRecordings(input: OperationInput<"GetCalendarRecordings">, options?: RequestOptions): Promise<OperationResponse<"GetCalendarRecordings">> {
    return this.transport.execute("GetCalendarRecordings", input, options);
  }

  /** Switch a calendar in or out of the reader's selection, and answer the selection it
   * left behind. The selection is what every period read is scoped to, so a toggle is how
   * a client changes which calendars a day, week or year is drawn from. */
  toggleCalendar(input: OperationInput<"ToggleCalendar">, options?: RequestOptions): Promise<OperationResponse<"ToggleCalendar">> {
    return this.transport.execute("ToggleCalendar", input, options);
  }

  /** Get The Screener — the pending count, and the senders waiting when asked for them */
  getClearances(input: OperationInput<"GetClearances"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetClearances">> {
    return this.transport.execute("GetClearances", input, options);
  }

  /** Screen several senders out at once. ids is a comma-separated list. */
  bulkUpdateClearances(input: OperationInput<"BulkUpdateClearances">, options?: RequestOptions): Promise<OperationResponse<"BulkUpdateClearances">> {
    return this.transport.execute("BulkUpdateClearances", input, options);
  }

  /** Clear The Screener — every pending sender is punted and reexamined on their next email */
  puntClearances(input: OperationInput<"PuntClearances"> = {}, options?: RequestOptions): Promise<OperationResponse<"PuntClearances">> {
    return this.transport.execute("PuntClearances", input, options);
  }

  /** Screen a sender in or out of The Screener
   *
   * designation_box_id files everything they send into that box instead of the Imbox.
   * spam marks what is already waiting as spam and trains the filter on it. */
  updateClearance(input: OperationInput<"UpdateClearance">, options?: RequestOptions): Promise<OperationResponse<"UpdateClearance">> {
    return this.transport.execute("UpdateClearance", input, options);
  }

  /** Clip part of an entry. Returns the new clip.
   *
   * HEY's account guards answer a write for an account that needs attention with a 303 to an
   * account page; this follows no redirect, so the 3xx is an error carrying its status. */
  createClip(input: OperationInput<"CreateClip">, options?: RequestOptions): Promise<OperationResponse<"CreateClip">> {
    return this.transport.execute("CreateClip", input, options);
  }

  /** List clips, newest first */
  listClips(input: OperationInput<"ListClips"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListClips">> {
    return this.transport.execute("ListClips", input, options);
  }

  /** Delete a clip. Returns no content. */
  deleteClip(input: OperationInput<"DeleteClip">, options?: RequestOptions): Promise<OperationResponse<"DeleteClip">> {
    return this.transport.execute("DeleteClip", input, options);
  }

  /** Create a collection. Without an account_id, HEY uses your first account. Returns the new
   * collection.
   *
   * HEY's account guards answer a write for an account that needs attention with a 303 to an
   * account page; this follows no redirect, so the 3xx is an error carrying its status. */
  createCollection(input: OperationInput<"CreateCollection">, options?: RequestOptions): Promise<OperationResponse<"CreateCollection">> {
    return this.transport.execute("CreateCollection", input, options);
  }

  /** List collections */
  listCollections(input: OperationInput<"ListCollections"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListCollections">> {
    return this.transport.execute("ListCollections", input, options);
  }

  /** Delete a collection. The threads in it are left alone. Returns no content.
   *
   * HEY's account guards answer a write for an account that needs attention with a 303 to an
   * account page before anything is deleted; that page would read as a success, so this follows
   * no redirect and the 3xx is an error carrying its status. */
  deleteCollection(input: OperationInput<"DeleteCollection">, options?: RequestOptions): Promise<OperationResponse<"DeleteCollection">> {
    return this.transport.execute("DeleteCollection", input, options);
  }

  /** Get a collection and one page of its active, accessible threads */
  getCollection(input: OperationInput<"GetCollection">, options?: RequestOptions): Promise<OperationResponse<"GetCollection">> {
    return this.transport.execute("GetCollection", input, options);
  }

  /** Rename a collection or change its summary */
  updateCollection(input: OperationInput<"UpdateCollection">, options?: RequestOptions): Promise<OperationResponse<"UpdateCollection">> {
    return this.transport.execute("UpdateCollection", input, options);
  }

  /** List contacts */
  listContacts(input: OperationInput<"ListContacts"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListContacts">> {
    return this.transport.execute("ListContacts", input, options);
  }

  /** Add a contact. Answers the contact that was created. */
  createContact(input: OperationInput<"CreateContact">, options?: RequestOptions): Promise<OperationResponse<"CreateContact">> {
    return this.transport.execute("CreateContact", input, options);
  }

  /** Erase Screened Out: delete every thread from the senders you screened out. HEY deletes them
   * in the background, so they can take a little while to go. */
  eraseScreenedOut(input: OperationInput<"EraseScreenedOut"> = {}, options?: RequestOptions): Promise<OperationResponse<"EraseScreenedOut">> {
    return this.transport.execute("EraseScreenedOut", input, options);
  }

  /** Get Screened Out: the threads of the senders you screened out, newest first. */
  getScreenedOutTopics(input: OperationInput<"GetScreenedOutTopics"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetScreenedOutTopics">> {
    return this.transport.execute("GetScreenedOutTopics", input, options);
  }

  /** Get a contact import: how far HEY got reading its vCard file. status is "pending",
   * "processing", "processed" or "failed"; processed_cards_count of cards_count are read. */
  getContactImport(input: OperationInput<"GetContactImport">, options?: RequestOptions): Promise<OperationResponse<"GetContactImport">> {
    return this.transport.execute("GetContactImport", input, options);
  }

  /** Hide a contact. Nothing is deleted — RevealContact brings them back. */
  hideContact(input: OperationInput<"HideContact">, options?: RequestOptions): Promise<OperationResponse<"HideContact">> {
    return this.transport.execute("HideContact", input, options);
  }

  /** Get a contact, with a page of the threads they are on */
  getContact(input: OperationInput<"GetContact">, options?: RequestOptions): Promise<OperationResponse<"GetContact">> {
    return this.transport.execute("GetContact", input, options);
  }

  /** Edit a contact. HEY rewrites the whole contact, so send every field: a name,
   * address or alias left out is cleared. Answers the contact, which is not always
   * the one addressed — promoting an alias makes the alias primary. */
  updateContact(input: OperationInput<"UpdateContact">, options?: RequestOptions): Promise<OperationResponse<"UpdateContact">> {
    return this.transport.execute("UpdateContact", input, options);
  }

  /** The files a contact sent, newest first, as the contact's files page lists them: the primary
   * copy of each, sent from the contact or any address HEY matches to them. Paged by the Link
   * header's `page`; a page can hold fewer files than its size, since a file whose upload is gone
   * is left out. 404 for a contact the person cannot reach. */
  listContactAttachments(input: OperationInput<"ListContactAttachments">, options?: RequestOptions): Promise<OperationResponse<"ListContactAttachments">> {
    return this.transport.execute("ListContactAttachments", input, options);
  }

  /** Stop bundling a contact's mail */
  unbundleContact(input: OperationInput<"UnbundleContact">, options?: RequestOptions): Promise<OperationResponse<"UnbundleContact">> {
    return this.transport.execute("UnbundleContact", input, options);
  }

  /** Bundle a contact so their mail arrives grouped */
  bundleContact(input: OperationInput<"BundleContact">, options?: RequestOptions): Promise<OperationResponse<"BundleContact">> {
    return this.transport.execute("BundleContact", input, options);
  }

  /** Screen a contact in or out. Status is "approved" or "denied". */
  updateContactClearance(input: OperationInput<"UpdateContactClearance">, options?: RequestOptions): Promise<OperationResponse<"UpdateContactClearance">> {
    return this.transport.execute("UpdateContactClearance", input, options);
  }

  /** The messages a contact sent the person, newest first, as the contact's "Just emails from"
   * page lists them: from the contact or any address HEY matches to them, to any of the person's
   * addresses. Paged by the Link header's `page`. 404 for a contact the person cannot reach. */
  listContactEmailsFrom(input: OperationInput<"ListContactEmailsFrom">, options?: RequestOptions): Promise<OperationResponse<"ListContactEmailsFrom">> {
    return this.transport.execute("ListContactEmailsFrom", input, options);
  }

  /** The messages the person sent a contact, newest first, as the contact's "Just emails to" page
   * lists them: from any of the person's addresses, to the contact or any address HEY matches to
   * them. Paged by the Link header's `page`. 404 for a contact the person cannot reach. */
  listContactEmailsTo(input: OperationInput<"ListContactEmailsTo">, options?: RequestOptions): Promise<OperationResponse<"ListContactEmailsTo">> {
    return this.transport.execute("ListContactEmailsTo", input, options);
  }

  /** Merge contacts into this one: each merged contact becomes an alias of it, and its email
   * address and mail go with it. HEY merges up to three at a time and names the rest unmerged.
   * A 422 merges nobody: none of the contacts can be merged into this one. HEY has no unmerge. */
  mergeContacts(input: OperationInput<"MergeContacts">, options?: RequestOptions): Promise<OperationResponse<"MergeContacts">> {
    return this.transport.execute("MergeContacts", input, options);
  }

  /** Clear the private note on a contact */
  deleteContactNote(input: OperationInput<"DeleteContactNote">, options?: RequestOptions): Promise<OperationResponse<"DeleteContactNote">> {
    return this.transport.execute("DeleteContactNote", input, options);
  }

  /** Read the private note kept on a contact */
  getContactNote(input: OperationInput<"GetContactNote">, options?: RequestOptions): Promise<OperationResponse<"GetContactNote">> {
    return this.transport.execute("GetContactNote", input, options);
  }

  /** Write the private note on a contact, replacing whatever was there */
  updateContactNote(input: OperationInput<"UpdateContactNote">, options?: RequestOptions): Promise<OperationResponse<"UpdateContactNote">> {
    return this.transport.execute("UpdateContactNote", input, options);
  }

  /** Tell HEY the person is editing the contact's note right now, as HEY's page does while
   * they type in it: HEY tells whoever has the note open, on the contact's typing stream,
   * that they are editing it. It answers 204 with nothing, and 404 for a
   * contact the person cannot reach. */
  createContactNoteTyping(input: OperationInput<"CreateContactNoteTyping">, options?: RequestOptions): Promise<OperationResponse<"CreateContactNoteTyping">> {
    return this.transport.execute("CreateContactNoteTyping", input, options);
  }

  /** Put a hidden contact back in the contact list */
  revealContact(input: OperationInput<"RevealContact">, options?: RequestOptions): Promise<OperationResponse<"RevealContact">> {
    return this.transport.execute("RevealContact", input, options);
  }

  /** Remove a contact's uploaded avatar and return to their default avatar. */
  deleteContactAvatar(input: OperationInput<"DeleteContactAvatar">, options?: RequestOptions): Promise<OperationResponse<"DeleteContactAvatar">> {
    return this.transport.execute("DeleteContactAvatar", input, options);
  }

  /** Set a contact's avatar to an already uploaded JPEG or PNG Active Storage blob.
   * CreateDirectUpload returns the signed blob ID this operation accepts. */
  updateContactAvatar(input: OperationInput<"UpdateContactAvatar">, options?: RequestOptions): Promise<OperationResponse<"UpdateContactAvatar">> {
    return this.transport.execute("UpdateContactAvatar", input, options);
  }

  /** Change the name or name tag of a user in the caller's account. Returns no content.
   * HEY answers 422 when it blocks the name change, and then changes nothing. */
  updateContactUser(input: OperationInput<"UpdateContactUser">, options?: RequestOptions): Promise<OperationResponse<"UpdateContactUser">> {
    return this.transport.execute("UpdateContactUser", input, options);
  }

  /** Get the name and name tag of a user in the caller's account, by the user's contact. */
  getContactUser(input: OperationInput<"GetContactUser">, options?: RequestOptions): Promise<OperationResponse<"GetContactUser">> {
    return this.transport.execute("GetContactUser", input, options);
  }

  /** Register this app's device for pushes and answer it. A token the person has registered
   * already is that device, now this session's, with nothing else of it changed. Signing the
   * session out removes the device. A session ended while the request was under way registers
   * nothing and is a 409; a missing token or platform, or an app or platform HEY has no name
   * for, is a 422, and a body without `device` a 400. */
  createDevice(input: OperationInput<"CreateDevice">, options?: RequestOptions): Promise<OperationResponse<"CreateDevice">> {
    return this.transport.execute("CreateDevice", input, options);
  }

  /** Remove a device, so HEY pushes to it no more; it answers 204. */
  destroyDevice(input: OperationInput<"DestroyDevice">, options?: RequestOptions): Promise<OperationResponse<"DestroyDevice">> {
    return this.transport.execute("DestroyDevice", input, options);
  }

  /** Revise a device with the fields sent, leaving the rest as they are; it answers 204. A
   * token another of the person's devices has, or an app or platform HEY has no name for, is a
   * 422; a body without `device` a 400. */
  updateDevice(input: OperationInput<"UpdateDevice">, options?: RequestOptions): Promise<OperationResponse<"UpdateDevice">> {
    return this.transport.execute("UpdateDevice", input, options);
  }

  /** The files people at a domain sent, newest first, as the domain's files page lists them:
   * approved senders at the domain, one file for each distinct content. Paged by the Link header's
   * `page`; a page can hold fewer files than its size, since a file whose upload is gone is left
   * out. 404 for a domain the person cannot reach. */
  listDomainAttachments(input: OperationInput<"ListDomainAttachments">, options?: RequestOptions): Promise<OperationResponse<"ListDomainAttachments">> {
    return this.transport.execute("ListDomainAttachments", input, options);
  }

  /** List draft messages */
  listDrafts(input: OperationInput<"ListDrafts"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListDrafts">> {
    return this.transport.execute("ListDrafts", input, options);
  }

  /** Trash all unsent drafts (Entries::DraftsController#destroy with id="all").
   * Trashed drafts can be restored. */
  deleteAllDrafts(input: OperationInput<"DeleteAllDrafts"> = {}, options?: RequestOptions): Promise<OperationResponse<"DeleteAllDrafts">> {
    return this.transport.execute("DeleteAllDrafts", input, options);
  }

  /** Trash a draft (Entries::DraftsController#destroy). The id is the draft's entry id,
   * as ListDrafts reports it. */
  deleteDraft(input: OperationInput<"DeleteDraft">, options?: RequestOptions): Promise<OperationResponse<"DeleteDraft">> {
    return this.transport.execute("DeleteDraft", input, options);
  }

  /** Get a prefilled forward of an entry, as HEY's own Forward builds it: a "Fwd:" subject,
   * blank recipients, and content holding the Name Tag of the address it goes from, if any,
   * then a "---------- Forwarded message ---------" header naming From, Date, Subject and To,
   * the original body in a blockquote, and each of the original's top-level files as a Trix
   * `<figure data-trix-attachment>` naming its stored blob by sgid.
   *
   * A forward starts a new thread of the person's own: fill in the recipients and send the
   * content with CreateMessage, not CreateReply. CreateMessage attaches the files those
   * figures name, the original's own rather than copies, so nothing is uploaded again; remove
   * a figure to leave its file out, as deleting it in HEY's composer does. The sending address
   * is picked as for a reply, the one the original came to: the prefill's sender, or its
   * creator when it names none, is the acting_sender_id to send it as.
   *
   * A scoped token needs read here; a HEY that predates that declaration refuses every scoped
   * token with insufficient_scope. Saving the forward takes write, and sending it send and
   * read, as for any CreateMessage. */
  newEntryForward(input: OperationInput<"NewEntryForward">, options?: RequestOptions): Promise<OperationResponse<"NewEntryForward">> {
    return this.transport.execute("NewEntryForward", input, options);
  }

  /** List the calendar files a message carried, by when each starts, as the web's invitation
   * card draws each: 50 files a page, ordered by attachment, and the next page in the Link
   * header. `state` is the card's branch: `reply_received` (a REPLY; `replied_by` is who
   * answered, when the reply names its sender), `out_of_date` (a newer revision came on
   * `newer_entry_id`), `cancelled`, `changed` (on a calendar since an older revision),
   * `on_calendar` (at `recording_id`) and `not_on_calendar`. The words shown are the
   * calendar's copy when it is on one at this revision, and the file's own otherwise.
   *
   * `invitation` is a REQUEST the person can answer, from `sender_email_address`;
   * `reply_status` is the answer the card shows chosen. `calendars` is the picker a file not
   * on a calendar offers, by name, with `calendar_id` the one chosen for them; a single
   * calendar is offered alone, and none means there is no calendar to add it to. 404 when the
   * message is not the person's. */
  listEntryIcalEvents(input: OperationInput<"ListEntryIcalEvents">, options?: RequestOptions): Promise<OperationResponse<"ListEntryIcalEvents">> {
    return this.transport.execute("ListEntryIcalEvents", input, options);
  }

  /** Answer an invitation a message carried (RSVP), from `sender_email_address`, one of the
   * person's own addresses. accepted, tentative and declined mail the organizer the answer;
   * needs_action and delegated record the person's attendance without mailing anyone. accepted
   * and tentative put the event on `calendar_id`, one of the person's own calendars, or bring the
   * calendar's copy up to this revision when it is already on one; a decline takes it off a
   * calendar nobody else is on, which deletes it. 404 when the message, the file or the calendar
   * is not the person's; 422 for a status that is none of these or a sender address that is not
   * the person's; 400 without calendar_event_outbound_reply.
   *
   * HEY answers a reply with a redirect and no body, 302 or 303, to the calendar file's page,
   * /entries/{entryId}/ical_events/{icalEventId}. It answers the same redirect having recorded
   * and sent nothing when the reply is not a decline, names no calendar, and the file is not on
   * one of the person's calendars yet: the web shows "Please choose a calendar" there. Nothing on
   * the wire tells the two apart, so give `calendar_id` for an invitation not on a calendar. HEY
   * answers with other redirects when it recorded nothing: to the family reactivation page when
   * the account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
   * is an error carrying its status; only a redirect to the calendar file's page is the answer.
   * The Go, Rust, Kotlin and Swift conveniences read the Location and answer or raise an error
   * that says no reply was sent; TypeScript's error carries the Location for a redirect on the
   * API's origin, which entryIcalEventAnswered reads.
   *
   * Open-world: it mails the organizer. Not resent after a failure, as no open-world write is. */
  replyToEntryIcalEvent(input: OperationInput<"ReplyToEntryIcalEvent">, options?: RequestOptions): Promise<OperationResponse<"ReplyToEntryIcalEvent">> {
    return this.transport.execute("ReplyToEntryIcalEvent", input, options);
  }

  /** Put a calendar file a message carried on a calendar, or bring the calendar's copy up to this
   * revision. A file already on one of the person's calendars is revised there, whatever
   * `calendar_id` says; one that is not goes on `calendar_id`, one of the person's own calendars,
   * and without it is left as it is. Nothing is mailed. 404 when the message, the file or the
   * calendar is not the person's.
   *
   * HEY answers with a redirect and no body, 302 or 303, to the calendar file's page,
   * /entries/{entryId}/ical_events/{icalEventId}, including when it left the file as it was.
   * It answers with other redirects when it synced nothing: to the family reactivation page when
   * the account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
   * is an error carrying its status; only a redirect to the calendar file's page is the sync. The
   * Go, Rust, Kotlin and Swift conveniences read the Location and answer the sync or an error that
   * says it was not made; TypeScript's error carries the Location for a redirect on the API's
   * origin, which entryIcalEventAnswered reads. */
  syncEntryIcalEvent(input: OperationInput<"SyncEntryIcalEvent">, options?: RequestOptions): Promise<OperationResponse<"SyncEntryIcalEvent">> {
    return this.transport.execute("SyncEntryIcalEvent", input, options);
  }

  /** Send it again: on the DeliveryError note HEY entered when it gave up sending a message,
   * send that message again, by its writer, under the same Message-ID and Date. `entryId` is
   * the DeliveryError note's, never the message's own. 204 when it is pressed (a second press
   * while the first is on its way counts as pressed); 422 when HEY refuses it (not the
   * message's writer, not the newest DeliveryError answering it, the thread no longer held, or
   * the account may not send); 404 when the note answers no message HEY mails. HEY answers
   * JSON alone here; the web has no such button. */
  sendEntryAgain(input: OperationInput<"SendEntryAgain">, options?: RequestOptions): Promise<OperationResponse<"SendEntryAgain">> {
    return this.transport.execute("SendEntryAgain", input, options);
  }

  /** Reply to an entry. A delivered reply answers the sent message; one saved as a draft
   * (entry.status "drafted") answers 204 with no body: the draft's id is in the Location
   * header, which names /messages/{entry_id}. The Go, Rust, Kotlin and Swift reply-draft
   * conveniences read it from there; a direct caller reads that header rather than a body.
   * A success whose body is empty or does not decode is an empty result, not an error
   * (heyLenientSuccess). A scheduled reply is a draft with a schedule, so it takes
   * entry.status "drafted" beside the scheduling fields (without it HEY delivers the reply
   * now), and is answered as one.
   *
   * Every redirect sent nothing: HEY's answer to a reply never names a HEY World post. HEY enters the
   * reply as a draft before it delivers it, and one it then keeps unsent (addressed to no one
   * it could deliver to, the account at its sending limit, or a delivery it could not queue)
   * is answered with a 303 to the thread with the draft expanded, or to the draft's editor:
   * the draft stays in Drafts. Reading the page it points to would report that as a success,
   * so this follows no redirect: a 3xx is an error carrying its status. */
  createReply(input: OperationInput<"CreateReply">, options?: RequestOptions): Promise<OperationResponse<"CreateReply">> {
    return this.transport.execute("CreateReply", input, options);
  }

  /** Get a prefilled reply to an entry: the quoted body and, in addressed, the
   * participating contacts a reply goes to as HEY computes them — the sender moved onto
   * the To line and the acting user's own addresses, aliases and catch-alls excluded. */
  newEntryReply(input: OperationInput<"NewEntryReply">, options?: RequestOptions): Promise<OperationResponse<"NewEntryReply">> {
    return this.transport.execute("NewEntryReply", input, options);
  }

  /** Restore an entry: HEY makes it active again if it was ever sent or received, and a draft
   * otherwise, whatever status it is in. A trashed message returns to its thread and a
   * trashed draft is a draft again; an entry in spam comes back the same way, and a message
   * coming back active is entered into its thread again as when it first arrived, which can
   * approve the people it was addressed to. HEY changes the entry's status, not its
   * thread's.
   *
   * The entry alone is restored, never its topic. A draft that was the only entry of its
   * topic took the topic to the trash with it (DeleteDraft), and restoring just the entry
   * leaves a draft on a trashed topic, which HEY empties from the trash with the rest:
   * restore that one with RestoreTopic, which brings back the topic and the draft together.
   * This operation is for a draft trashed out of a thread that stayed, which RestoreTopic
   * leaves in the trash.
   *
   * Open-world, on two counts. Before it changes anything HEY sends on an entry Undo Send
   * still holds, as it does before every entry status change, so this is not a way to call a
   * send back (UndoTopicSend is); the delivery makes the thread active. HEY sends only a draft,
   * though: a held message DeleteMessage trashed is not sent, its pending send is dropped, and
   * it comes back an unsent draft. And a draft keeps its
   * schedule in the trash, so a restored scheduled draft goes when it comes due; a scoped
   * token needs send for that, as well as write. Not resent after a failure, as no open-world
   * write is.
   *
   * HEY answers a restore with a redirect and no body, 302 or 303 to the entry's thread,
   * /topics/{topicId}. A held message HEY may not send, or one addressed to nobody, goes back
   * to Drafts unsent and the restore goes on. HEY answers with other redirects when it
   * restored nothing: to the draft's editor (/messages/{entryId}/edit) when the send of a
   * message Undo Send holds failed any other way, which it keeps holding, and to the family
   * reactivation page when the
   * account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
   * is an error carrying its status; only a redirect to /topics/{topicId}, the thread alone,
   * is the restore. The Go, Rust, Kotlin and Swift conveniences read the Location and answer
   * a restore or an error that says which; TypeScript's error carries the Location for a
   * redirect on the API's origin. */
  restoreEntry(input: OperationInput<"RestoreEntry">, options?: RequestOptions): Promise<OperationResponse<"RestoreEntry">> {
    return this.transport.execute("RestoreEntry", input, options);
  }

  /** Mark an entry as spam. The whole thread goes to spam with it. When the thread was
   * active, HEY also drops every mail-analysis exception its sender had earned, so their mail
   * is flagged again as it was before anyone vouched for it; marking the thread not spam
   * (MarkTopicHam) stores at most this thread's exception again, never the others, so this is
   * destructive. The sender is screened out for the acting user when every thread from them
   * that the user can see is spam.
   *
   * Open-world: before it changes anything HEY sends on an entry Undo Send still holds, as it
   * does before every entry status change, so marking a message the caller has just sent
   * delivers it now rather than calling it back (UndoTopicSend calls a send back). Not resent
   * after a failure, as no open-world write is.
   *
   * HEY acknowledges the mark with 204 and no body, and only that. A held message HEY may not
   * send, or one addressed to nobody, goes back to Drafts unsent and the mark goes on. When the
   * send fails any other way, HEY marks nothing, keeps holding the message, and answers a
   * redirect to the draft's editor (/messages/{entryId}/edit); an account whose family
   * organizer has to reactivate it is answered with a redirect too. Neither is a mark, so this
   * follows no redirect: a 3xx is an error carrying its status. */
  markEntrySpam(input: OperationInput<"MarkEntrySpam">, options?: RequestOptions): Promise<OperationResponse<"MarkEntrySpam">> {
    return this.transport.execute("MarkEntrySpam", input, options);
  }

  /** Get The Feed */
  getFeedbox(input: OperationInput<"GetFeedbox"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetFeedbox">> {
    return this.transport.execute("GetFeedbox", input, options);
  }

  /** Create a folder (label) on its own, with no postings filed in it. A name that's already a
   * label answers that label (200) rather than making a second; a new one answers 201. Both
   * return the label. */
  createFolder(input: OperationInput<"CreateFolder">, options?: RequestOptions): Promise<OperationResponse<"CreateFolder">> {
    return this.transport.execute("CreateFolder", input, options);
  }

  /** Get a folder (label) and the postings filed in it */
  getFolder(input: OperationInput<"GetFolder">, options?: RequestOptions): Promise<OperationResponse<"GetFolder">> {
    return this.transport.execute("GetFolder", input, options);
  }

  /** Get the current identity (authenticated user profile) */
  getIdentity(input: OperationInput<"GetIdentity"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetIdentity">> {
    return this.transport.execute("GetIdentity", input, options);
  }

  /** Turn automatic time zone on or off. With a time_zone, HEY stores that zone
   * too; without one it keeps the current zone. Returns no content; GetIdentity
   * serves the stored settings as `auto_time_zone` and `time_zone`. */
  updateAutoTimeZone(input: OperationInput<"UpdateAutoTimeZone">, options?: RequestOptions): Promise<OperationResponse<"UpdateAutoTimeZone">> {
    return this.transport.execute("UpdateAutoTimeZone", input, options);
  }

  /** Choose the address new mail is sent from. A contact_id names one of the
   * identity's senders (GetIdentity's `senders`); null sends from the address
   * last used. Returns no content; GetIdentity marks the stored choice as the
   * sender with `default: true`. */
  updateDefaultSender(input: OperationInput<"UpdateDefaultSender">, options?: RequestOptions): Promise<OperationResponse<"UpdateDefaultSender">> {
    return this.transport.execute("UpdateDefaultSender", input, options);
  }

  /** Set whether HEY renders times on a 12-hour or a 24-hour clock. Answers the
   * stored preference. The parameter is the web toggle's, said honestly: true
   * for the 24-hour clock, false for the 12-hour one. */
  updateTimeFormat(input: OperationInput<"UpdateTimeFormat">, options?: RequestOptions): Promise<OperationResponse<"UpdateTimeFormat">> {
    return this.transport.execute("UpdateTimeFormat", input, options);
  }

  /** Turn undo send on or off: with it on, HEY holds outgoing mail briefly so it
   * can be taken back. Returns no content; GetIdentity serves the stored setting
   * as `undo_send`. */
  updateUndoSend(input: OperationInput<"UpdateUndoSend">, options?: RequestOptions): Promise<OperationResponse<"UpdateUndoSend">> {
    return this.transport.execute("UpdateUndoSend", input, options);
  }

  /** Get the Imbox */
  getImbox(input: OperationInput<"GetImbox"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetImbox">> {
    return this.transport.execute("GetImbox", input, options);
  }

  /** Get the Imbox's Previously Seen postings */
  getImboxSeen(input: OperationInput<"GetImboxSeen"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetImboxSeen">> {
    return this.transport.execute("GetImboxSeen", input, options);
  }

  /** Create a new message (start a new topic).
   * The acting sender ID must be included; the Go SDK resolves this automatically.
   * Every message is created drafted on HEY's side; without entry.status the server
   * delivers it and answers the sent message, while entry.status "drafted" leaves it as a
   * draft and answers 204 with no body: the draft's id is in the Location header, which
   * names /messages/{entry_id}. The Go, Rust, Kotlin and Swift draft conveniences read it
   * from there; a direct caller reads that header rather than a body. A success whose body
   * is empty or does not decode — that 204, or a delivery whose answer is unreadable — is an
   * empty result, not an error (heyLenientSuccess). A scheduled send is a draft with a
   * schedule, so it takes entry.status "drafted" beside the scheduling fields (without it HEY
   * delivers the message now), and is answered as one: 204 and its Location. A message addressed to HEY World alone,
   * by an author HEY lets publish, is published rather than mailed, and HEY answers with a
   * 303 to the post (/world/posts/{token}): that redirect is the send. Addressing HEY World
   * takes a session-equivalent token: under a scoped one HEY refuses the request with an
   * insufficient_scope error before it writes anything. An author HEY does not let publish
   * gets an ordinary delivery.
   *
   * Any other redirect sent nothing. HEY enters every new message as a draft before it
   * delivers it, and one it then keeps unsent (addressed to no one it could deliver to, the
   * account at its sending limit, or a delivery it could not queue) is answered with a 303 to
   * the draft's editor: the draft stays in Drafts. Reading the page it points to would report
   * that as a success, so this follows no redirect: a 3xx is an error carrying its status,
   * World's 303 included. The hand-written send conveniences tell the World post from the
   * rest. A forward is a new message too: HEY's forward form posts to the same action, so a
   * forward sent here is answered as any other new message is. */
  createMessage(input: OperationInput<"CreateMessage">, options?: RequestOptions): Promise<OperationResponse<"CreateMessage">> {
    return this.transport.execute("CreateMessage", input, options);
  }

  /** Trash one message (MessagesController#destroy), identified by its entry id from
   * GetMessage or GetTopicEntries, not a topic or box item id. Other active messages
   * stay in the thread. The thread goes to the trash too when the message is its only
   * entry, or when the thread is active and this was its last active message; a thread
   * in Spam with other messages stays in Spam. On a shared thread the message is trashed
   * for everyone with access, not just the caller: its status is the message's own, not
   * each person's. This does not recall mail already delivered to recipients.
   *
   * Destructive: trashing a message Undo Send still holds cancels the send, and no
   * restore gives it back. When the hold ends HEY delivers the message only if it is
   * still a draft, so a trashed one goes to no one and its pending send is dropped.
   * RestoreEntry brings it back as an unsent draft, dropping the pending send first if
   * the hold has not ended; only a new send delivers it. When this also trashed the
   * thread (a held new message is its thread's only entry), restore the message with
   * RestoreEntry before the thread with RestoreTopic: RestoreTopic does not drop the
   * pending send, so called first, inside the hold, it puts the message back as a draft
   * that HEY then sends.
   *
   * HEY answers JSON requests with 204 and no body. RestoreEntry brings the message
   * back when its thread remains active; RestoreTopic restores a trashed thread.
   * Unlike DeleteDraft, this accepts sent and received messages as well as drafts. */
  deleteMessage(input: OperationInput<"DeleteMessage">, options?: RequestOptions): Promise<OperationResponse<"DeleteMessage">> {
    return this.transport.execute("DeleteMessage", input, options);
  }

  /** Get a message */
  getMessage(input: OperationInput<"GetMessage">, options?: RequestOptions): Promise<OperationResponse<"GetMessage">> {
    return this.transport.execute("GetMessage", input, options);
  }

  /** Revise a message entry (MessagesController#update). With entry.status "drafted" the
   * entry is saved as a draft (204 + Location, like CreateMessage, and no body); without
   * it a draft is delivered through the undo-delay window and HEY answers the sent
   * message; a success whose body is empty or does not decode is an empty result, not an
   * error (heyLenientSuccess). A draft addressed to HEY World alone is published rather
   * than mailed, and HEY answers with a 303 to the post (/world/posts/{token}): that
   * redirect is the send. A trashed draft that was never sent is restored first.
   *
   * Any other redirect saved or sent nothing: HEY redirects an entry it will not revise (a
   * message sent and since trashed) to where it was, and a draft it kept unsent (addressed to
   * no one it could deliver to, the account at its sending limit, or a delivery it could not
   * queue) to its editor. Reading the page it points to would report that as a success, so
   * this follows no redirect: a 3xx is an error carrying its status, World's 303 included.
   * The hand-written SendDraft and UpdateDraft conveniences tell the World post from the rest.
   * The revision is not a patch: subject, content and any scheduled delivery are rewritten
   * from this request (an omitted scheduled delivery clears one), while recipients are
   * replaced only when entry.addressed is present.
   *
   * Not naturally idempotent despite the PUT: without the drafted status this request
   * *delivers*, so a transparent retry after an ambiguous first attempt could send the
   * message again. The client must not retry it. */
  updateMessage(input: OperationInput<"UpdateMessage">, options?: RequestOptions): Promise<OperationResponse<"UpdateMessage">> {
    return this.transport.execute("UpdateMessage", input, options);
  }

  /** The files attached to a message, in the order they appear in its content, each with its
   * number: the attachment GetMessageAttachment and GetMessageAttachmentPage take. Numbers
   * count from 1, and a file that appears twice takes two. They can have gaps: a file since
   * purged, or one the message doesn't hold, keeps its number and is left out of the list, so
   * read each item's attachment, never its index. A received or sent message's numbers don't
   * change; a draft's do as it's edited, each naming the file in that place now. A message whose sender the caller hasn't screened in, or one in Spam, is
   * forbidden ({"error": "not_screened_in"} or {"error": "spam"}). */
  listMessageAttachments(input: OperationInput<"ListMessageAttachments">, options?: RequestOptions): Promise<OperationResponse<"ListMessageAttachments">> {
    return this.transport.execute("ListMessageAttachments", input, options);
  }

  /** A file attached to a message: what it is, how many pages it has, and, for plain text and
   * CSV, its text. attachment is the file's number, as ListMessageAttachments gives it; a
   * number it doesn't list is not found. A message whose sender the caller hasn't screened in, or one in Spam, is forbidden
   * ({"error": "not_screened_in"} or {"error": "spam"}). A file HEY
   * can't read answers 422 with {"error": ...}: "password_protected", "unreadable" or
   * "too_large". A PDF's pages are counted by the renderer, which answers 503 with
   * Retry-After while it's busy; that is retried. */
  getMessageAttachment(input: OperationInput<"GetMessageAttachment">, options?: RequestOptions): Promise<OperationResponse<"GetMessageAttachment">> {
    return this.transport.execute("GetMessageAttachment", input, options);
  }

  /** One page of a message's attachment, rendered as a JPEG no larger than 1568 pixels on its
   * long edge: a PDF's page, or an image (page 1 only). attachment is the file's number, as
   * GetMessageAttachment takes it. page counts from 1 and must be no more than the
   * attachment's page count; one past it is not found. A file HEY can't render answers 422
   * with {"error": ...}: "password_protected", "unreadable", "unsupported" (not a PDF or an
   * image) or "too_large". Rendering is limited per caller (429) and answers 503 with
   * Retry-After while the renderer is busy; both are retried. Screening and Spam refuse it as
   * GetMessageAttachment does. */
  getMessageAttachmentPage(input: OperationInput<"GetMessageAttachmentPage">, options?: RequestOptions): Promise<OperationResponse<"GetMessageAttachmentPage">> {
    return this.transport.execute("GetMessageAttachmentPage", input, options);
  }

  /** A draft's editable state: content, recipients and scheduled delivery as the
   * composer would load them (GET /messages/{id}/edit). */
  getMessageEdit(input: OperationInput<"GetMessageEdit">, options?: RequestOptions): Promise<OperationResponse<"GetMessageEdit">> {
    return this.transport.execute("GetMessageEdit", input, options);
  }

  /** A message as it was emailed: its whole RFC 822 source, headers and every MIME part, as
   * the web app's "View original" downloads it. A message that was never emailed, such as a
   * sign-up welcome, has no original and is a 404. Each SDK writes the source to a destination
   * as it arrives rather than holding it. */
  downloadMessageOriginal(input: OperationInput<"DownloadMessageOriginal">, destination: WritableStream<Uint8Array>, options?: RequestOptions): Promise<DownloadResponse> {
    return this.transport.download("DownloadMessageOriginal", input, destination, options);
  }

  /** List the caller's contact groups in an account, by name. Each group carries the number of
   * its contacts; ListContactGroupContacts lists them. */
  listContactGroups(input: OperationInput<"ListContactGroups">, options?: RequestOptions): Promise<OperationResponse<"ListContactGroups">> {
    return this.transport.execute("ListContactGroups", input, options);
  }

  /** Add a contact group. Answers the group that was created. A group holds at most 1,000
   * contacts; HEY refuses more with a 422 and looks up none of them. */
  createContactGroup(input: OperationInput<"CreateContactGroup">, options?: RequestOptions): Promise<OperationResponse<"CreateContactGroup">> {
    return this.transport.execute("CreateContactGroup", input, options);
  }

  /** Delete a contact group. The group is gone for good; its contacts stay. Returns no content. */
  deleteContactGroup(input: OperationInput<"DeleteContactGroup">, options?: RequestOptions): Promise<OperationResponse<"DeleteContactGroup">> {
    return this.transport.execute("DeleteContactGroup", input, options);
  }

  /** Get one of the caller's contact groups. */
  getContactGroup(input: OperationInput<"GetContactGroup">, options?: RequestOptions): Promise<OperationResponse<"GetContactGroup">> {
    return this.transport.execute("GetContactGroup", input, options);
  }

  /** Change a contact group. Only the fields sent change. A group holds at most 1,000 contacts;
   * HEY refuses more with a 422 and changes nothing. Returns no content. */
  updateContactGroup(input: OperationInput<"UpdateContactGroup">, options?: RequestOptions): Promise<OperationResponse<"UpdateContactGroup">> {
    return this.transport.execute("UpdateContactGroup", input, options);
  }

  /** List a contact group's contacts, in the order they were added. */
  listContactGroupContacts(input: OperationInput<"ListContactGroupContacts">, options?: RequestOptions): Promise<OperationResponse<"ListContactGroupContacts">> {
    return this.transport.execute("ListContactGroupContacts", input, options);
  }

  /** List the caller's threads shared with a public link in an account, newest first. */
  listPublications(input: OperationInput<"ListPublications">, options?: RequestOptions): Promise<OperationResponse<"ListPublications">> {
    return this.transport.execute("ListPublications", input, options);
  }

  /** Turn off a thread's public link. Publishing the thread again makes a new link, so
   * the old one is gone for good. Returns no content. */
  deletePublication(input: OperationInput<"DeletePublication">, options?: RequestOptions): Promise<OperationResponse<"DeletePublication">> {
    return this.transport.execute("DeletePublication", input, options);
  }

  /** List what an account recycles: the Feed, on every page; the contacts and domains with a
   * recycler, newest first; and, on the first page only, heavy senders HEY suggests recycling. */
  listRecyclables(input: OperationInput<"ListRecyclables">, options?: RequestOptions): Promise<OperationResponse<"ListRecyclables">> {
    return this.transport.execute("ListRecyclables", input, options);
  }

  /** Stop recycling a contact's or box's mail. Returns no content. */
  deleteRecycler(input: OperationInput<"DeleteRecycler">, options?: RequestOptions): Promise<OperationResponse<"DeleteRecycler">> {
    return this.transport.execute("DeleteRecycler", input, options);
  }

  /** Recycle a contact's or box's mail after a period. Returns no content. */
  updateRecycler(input: OperationInput<"UpdateRecycler">, options?: RequestOptions): Promise<OperationResponse<"UpdateRecycler">> {
    return this.transport.execute("UpdateRecycler", input, options);
  }

  /** List the auto responder of every account the identity can reach, newest account first. */
  listAutoResponders(input: OperationInput<"ListAutoResponders"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListAutoResponders">> {
    return this.transport.execute("ListAutoResponders", input, options);
  }

  /** The senders already screened in or out */
  getMyClearances(input: OperationInput<"GetMyClearances"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetMyClearances">> {
    return this.transport.execute("GetMyClearances", input, options);
  }

  /** Rescreen a sender who was already screened in or out */
  updateMyClearance(input: OperationInput<"UpdateMyClearance">, options?: RequestOptions): Promise<OperationResponse<"UpdateMyClearance">> {
    return this.transport.execute("UpdateMyClearance", input, options);
  }

  /** List the senders whose mail HEY redelivers, newest first. */
  listInboundRedeliveries(input: OperationInput<"ListInboundRedeliveries"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListInboundRedeliveries">> {
    return this.transport.execute("ListInboundRedeliveries", input, options);
  }

  /** Stop redelivering a sender's mail. Returns no content. */
  deleteInboundRedelivery(input: OperationInput<"DeleteInboundRedelivery">, options?: RequestOptions): Promise<OperationResponse<"DeleteInboundRedelivery">> {
    return this.transport.execute("DeleteInboundRedelivery", input, options);
  }

  /** Get navigation items */
  getNavigation(input: OperationInput<"GetNavigation"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetNavigation">> {
    return this.transport.execute("GetNavigation", input, options);
  }

  /** List the threads, contacts, domains and collections that notify the identity, by kind and
   * then newest first, and whether the Imbox does. Every page carries the Imbox. */
  listNotificationBells(input: OperationInput<"ListNotificationBells"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListNotificationBells">> {
    return this.transport.execute("ListNotificationBells", input, options);
  }

  /** Stop push notifications for a thread, contact or box. Returns no content. */
  disableNotificationBell(input: OperationInput<"DisableNotificationBell">, options?: RequestOptions): Promise<OperationResponse<"DisableNotificationBell">> {
    return this.transport.execute("DisableNotificationBell", input, options);
  }

  /** Get push notifications for a thread, contact or box. Returns no content. */
  enableNotificationBell(input: OperationInput<"EnableNotificationBell">, options?: RequestOptions): Promise<OperationResponse<"EnableNotificationBell">> {
    return this.transport.execute("EnableNotificationBell", input, options);
  }

  /** Flip push notifications for a thread, contact or box. Returns no content. */
  toggleNotificationBell(input: OperationInput<"ToggleNotificationBell">, options?: RequestOptions): Promise<OperationResponse<"ToggleNotificationBell">> {
    return this.transport.execute("ToggleNotificationBell", input, options);
  }

  /** Leave the HEY Spam Corps (My::SpamSpottersController#destroy). Returns no content. */
  leaveSpamCorps(input: OperationInput<"LeaveSpamCorps"> = {}, options?: RequestOptions): Promise<OperationResponse<"LeaveSpamCorps">> {
    return this.transport.execute("LeaveSpamCorps", input, options);
  }

  /** Join the HEY Spam Corps (My::SpamSpottersController#create). Returns no content; GetIdentity
   * serves membership as `spam_spotter`. */
  joinSpamCorps(input: OperationInput<"JoinSpamCorps"> = {}, options?: RequestOptions): Promise<OperationResponse<"JoinSpamCorps">> {
    return this.transport.execute("JoinSpamCorps", input, options);
  }

  /** Change a user's auto responder. Only the fields sent change. Returns no content.
   * While it is active HEY answers mail with it, which reaches people outside the
   * mailbox, so the write is not sent again. */
  updateAutoResponder(input: OperationInput<"UpdateAutoResponder">, options?: RequestOptions): Promise<OperationResponse<"UpdateAutoResponder">> {
    return this.transport.execute("UpdateAutoResponder", input, options);
  }

  /** Get one user's auto responder. */
  getAutoResponder(input: OperationInput<"GetAutoResponder">, options?: RequestOptions): Promise<OperationResponse<"GetAutoResponder">> {
    return this.transport.execute("GetAutoResponder", input, options);
  }

  /** Revoke an access or a refresh token the client was handed: what a sign-out asks. A token
   * from an authorization withdraws that authorization, every token minted from it, and a
   * session it started itself; a browser session it was granted from stays signed in. A token
   * from before authorizations were recorded ends the session behind it. HEY answers 200 {} for a token that names nothing, the point of
   * revoking it reached, and refuses one another client was handed (invalid_client, 401).
   * The token goes in the body, never the query, where logs would keep it, so this DELETE has
   * a payload: HEY reads its params from either, and every SDK's client sends one. */
  revokeToken(input: OperationInput<"RevokeToken">, options?: RequestOptions): Promise<OperationResponse<"RevokeToken">> {
    return this.transport.execute("RevokeToken", input, options);
  }

  /** Trade an authorization code, or a refresh token, for tokens. `grant_type` names which:
   * "authorization_code" sends `code`, `redirect_uri` and `code_verifier` (PKCE), and
   * "refresh_token" sends `refresh_token`. Every grant names the client and the install it is
   * for. A refresh answers a refresh token beside the new access token: the one it was sent,
   * unchanged, unless HEY rotates the client's refresh tokens, when it is the next one and the
   * one sent is spent. Keep whichever comes back: presenting a spent one again, past a short
   * grace, revokes the authorization it came from. Not sent again after a failure: a code is redeemed once. */
  createToken(input: OperationInput<"CreateToken">, options?: RequestOptions): Promise<OperationResponse<"CreateToken">> {
    return this.transport.execute("CreateToken", input, options);
  }

  /** Get the Paper Trail */
  getTrailbox(input: OperationInput<"GetTrailbox"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetTrailbox">> {
    return this.transport.execute("GetTrailbox", input, options);
  }

  /** Remove a selection of postings from their Set Aside group */
  removePostingsFromBoxGroup(input: OperationInput<"RemovePostingsFromBoxGroup">, options?: RequestOptions): Promise<OperationResponse<"RemovePostingsFromBoxGroup">> {
    return this.transport.execute("RemovePostingsFromBoxGroup", input, options);
  }

  /** Add a selection of postings to a Set Aside group */
  addPostingsToBoxGroup(input: OperationInput<"AddPostingsToBoxGroup">, options?: RequestOptions): Promise<OperationResponse<"AddPostingsToBoxGroup">> {
    return this.transport.execute("AddPostingsToBoxGroup", input, options);
  }

  /** Pop a selection of postings out of Bubble Up */
  cancelPostingsBubbleUp(input: OperationInput<"CancelPostingsBubbleUp">, options?: RequestOptions): Promise<OperationResponse<"CancelPostingsBubbleUp">> {
    return this.transport.execute("CancelPostingsBubbleUp", input, options);
  }

  /** Schedule a selection of postings to Bubble Up.
   *
   * HEY's scheduler takes a `slot` — today, tomorrow, weekend, next_week, surprise_me
   * or custom — and a custom slot also carries the `date` (YYYY-MM-DD) to Bubble Up on,
   * at HEY's morning hour. The today slot lands at HEY's evening hour of the current
   * day instead, and both hours are UTC over JSON. An unknown slot, or a custom slot
   * without a date, is a server error rather than a validation response, so callers
   * check both first. Responds 201 Created. */
  schedulePostingsBubbleUp(input: OperationInput<"SchedulePostingsBubbleUp">, options?: RequestOptions): Promise<OperationResponse<"SchedulePostingsBubbleUp">> {
    return this.transport.execute("SchedulePostingsBubbleUp", input, options);
  }

  /** Bubble a selection of postings up right now */
  bubbleUpPostingsNow(input: OperationInput<"BubbleUpPostingsNow">, options?: RequestOptions): Promise<OperationResponse<"BubbleUpPostingsNow">> {
    return this.transport.execute("BubbleUpPostingsNow", input, options);
  }

  /** Remove a selection of postings from a folder, or from every folder when folder_id is omitted */
  unfilePostings(input: OperationInput<"UnfilePostings">, options?: RequestOptions): Promise<OperationResponse<"UnfilePostings">> {
    return this.transport.execute("UnfilePostings", input, options);
  }

  /** File a selection of postings into an existing folder (label) */
  filePostings(input: OperationInput<"FilePostings">, options?: RequestOptions): Promise<OperationResponse<"FilePostings">> {
    return this.transport.execute("FilePostings", input, options);
  }

  /** Create a folder (label) and file a selection of postings into it */
  createFolderForPostings(input: OperationInput<"CreateFolderForPostings">, options?: RequestOptions): Promise<OperationResponse<"CreateFolderForPostings">> {
    return this.transport.execute("CreateFolderForPostings", input, options);
  }

  /** Move postings to a box (bulk).
   * Mirrors HEY's Postings::MovesController: `posting_ids` plus the target `box_id`
   * (an ID from ListBoxes; the box `kind` field identifies imbox, feedbox, asidebox,
   * laterbox, trailbox). Responds 204 No Content. */
  movePostings(input: OperationInput<"MovePostings">, options?: RequestOptions): Promise<OperationResponse<"MovePostings">> {
    return this.transport.execute("MovePostings", input, options);
  }

  /** Unmute postings (bulk).
   * Mirrors HEY's Postings::MutingsController#destroy. `posting_ids` is sent as a
   * comma-separated query string because DELETE carries no body. Responds 201 Created. */
  unmutePostings(input: OperationInput<"UnmutePostings">, options?: RequestOptions): Promise<OperationResponse<"UnmutePostings">> {
    return this.transport.execute("UnmutePostings", input, options);
  }

  /** Mute postings (bulk) — stop notifications for their threads.
   * Mirrors HEY's Postings::MutingsController#create. Responds 201 Created. */
  mutePostings(input: OperationInput<"MutePostings">, options?: RequestOptions): Promise<OperationResponse<"MutePostings">> {
    return this.transport.execute("MutePostings", input, options);
  }

  /** Mark postings as seen */
  markPostingsSeen(input: OperationInput<"MarkPostingsSeen">, options?: RequestOptions): Promise<OperationResponse<"MarkPostingsSeen">> {
    return this.transport.execute("MarkPostingsSeen", input, options);
  }

  /** Mark a selection of postings as spam.
   *
   * Over ten postings the server hands the work to a background job, so the effect is
   * eventually consistent. */
  markPostingsSpam(input: OperationInput<"MarkPostingsSpam">, options?: RequestOptions): Promise<OperationResponse<"MarkPostingsSpam">> {
    return this.transport.execute("MarkPostingsSpam", input, options);
  }

  /** Move postings to the trash (bulk).
   * Mirrors HEY's Postings::TrashController. For JSON requests the server treats
   * the removal decision as made (shared topics: your access is removed).
   * Responds 204 No Content. */
  trashPostings(input: OperationInput<"TrashPostings">, options?: RequestOptions): Promise<OperationResponse<"TrashPostings">> {
    return this.transport.execute("TrashPostings", input, options);
  }

  /** Mark postings as unseen */
  markPostingsUnseen(input: OperationInput<"MarkPostingsUnseen">, options?: RequestOptions): Promise<OperationResponse<"MarkPostingsUnseen">> {
    return this.transport.execute("MarkPostingsUnseen", input, options);
  }

  /** List the unseen postings inside a bundle posting.
   *
   * A bundle posting groups one contact's unseen mail; this is its contents — the member
   * postings, newest first, paged by cursor like a box. The posting must be a bundle. */
  getBundleUnseenPostings(input: OperationInput<"GetBundleUnseenPostings">, options?: RequestOptions): Promise<OperationResponse<"GetBundleUnseenPostings">> {
    return this.transport.execute("GetBundleUnseenPostings", input, options);
  }

  /** Create an Active Storage direct upload for an outgoing attachment.
   * The returned URL is self-authenticating and accepts the raw file bytes via PUT. */
  createDirectUpload(input: OperationInput<"CreateDirectUpload">, options?: RequestOptions): Promise<OperationResponse<"CreateDirectUpload">> {
    return this.transport.execute("CreateDirectUpload", input, options);
  }

  /** Get the Reply Later box */
  getLaterbox(input: OperationInput<"GetLaterbox"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetLaterbox">> {
    return this.transport.execute("GetLaterbox", input, options);
  }

  /** Enter sudo with the person's password, which a 403 {"error": "sudo_required"} asks for;
   * it answers 204, and the refused call is made again. A wrong password is a 422
   * {"error": "invalid_password"}, a right one that has been breached a 422
   * {"error": "password_change_required"} with no sudo, and too many tries a 429
   * {"error": "rate_limited"}. Never retried: each try counts against the limit. */
  createSudoSession(input: OperationInput<"CreateSudoSession">, options?: RequestOptions): Promise<OperationResponse<"CreateSudoSession">> {
    return this.transport.execute("CreateSudoSession", input, options);
  }

  /** Get the Set Aside box */
  getAsidebox(input: OperationInput<"GetAsidebox"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetAsidebox">> {
    return this.transport.execute("GetAsidebox", input, options);
  }

  /** Create a snippet. Returns the new snippet.
   *
   * HEY's account guards answer a write for an account that needs attention with a 303 to an
   * account page; this follows no redirect, so the 3xx is an error carrying its status. */
  createSnippet(input: OperationInput<"CreateSnippet">, options?: RequestOptions): Promise<OperationResponse<"CreateSnippet">> {
    return this.transport.execute("CreateSnippet", input, options);
  }

  /** List snippets, alphabetically */
  listSnippets(input: OperationInput<"ListSnippets"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListSnippets">> {
    return this.transport.execute("ListSnippets", input, options);
  }

  /** Delete a snippet. Returns no content. */
  deleteSnippet(input: OperationInput<"DeleteSnippet">, options?: RequestOptions): Promise<OperationResponse<"DeleteSnippet">> {
    return this.transport.execute("DeleteSnippet", input, options);
  }

  /** Rename a snippet or change its content. Fields left out are left alone. Returns no content. */
  updateSnippet(input: OperationInput<"UpdateSnippet">, options?: RequestOptions): Promise<OperationResponse<"UpdateSnippet">> {
    return this.transport.execute("UpdateSnippet", input, options);
  }

  /** List stickies, newest position first */
  listStickies(input: OperationInput<"ListStickies"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListStickies">> {
    return this.transport.execute("ListStickies", input, options);
  }

  /** Write a new sticky */
  createSticky(input: OperationInput<"CreateSticky">, options?: RequestOptions): Promise<OperationResponse<"CreateSticky">> {
    return this.transport.execute("CreateSticky", input, options);
  }

  /** Reposition a sticky on the board */
  moveSticky(input: OperationInput<"MoveSticky">, options?: RequestOptions): Promise<OperationResponse<"MoveSticky">> {
    return this.transport.execute("MoveSticky", input, options);
  }

  /** Throw a sticky away */
  deleteSticky(input: OperationInput<"DeleteSticky">, options?: RequestOptions): Promise<OperationResponse<"DeleteSticky">> {
    return this.transport.execute("DeleteSticky", input, options);
  }

  /** Edit a sticky */
  updateSticky(input: OperationInput<"UpdateSticky">, options?: RequestOptions): Promise<OperationResponse<"UpdateSticky">> {
    return this.transport.execute("UpdateSticky", input, options);
  }

  /** Where the storefront takes the account owner to pay for HEY: an address carrying a
   * sign-in token good for 30 seconds, so it is asked for as the person taps and opened at
   * once. The owner of the user's account alone (403 otherwise). HEY hands it only to a client
   * that stands in for the person's browser (the iPhone app's token does; a token from the
   * macOS app or the CLI is a 403), and it is the same answer whatever the User-Agent. */
  getStorefrontLocation(input: OperationInput<"GetStorefrontLocation">, options?: RequestOptions): Promise<OperationResponse<"GetStorefrontLocation">> {
    return this.transport.execute("GetStorefrontLocation", input, options);
  }

  /** Get all topics (everything view) */
  getEverythingTopics(input: OperationInput<"GetEverythingTopics"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetEverythingTopics">> {
    return this.transport.execute("GetEverythingTopics", input, options);
  }

  /** Get the Catch-all: threads sent to addresses on your own domain that nobody has
   * (Topics::NettingsController#index). Only an account owner with Catch-all turned on can
   * read it; anyone else is refused with a 403. Pages run newest first by the cursor in `next`,
   * passed back as `after`. */
  getTopicNettings(input: OperationInput<"GetTopicNettings"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetTopicNettings">> {
    return this.transport.execute("GetTopicNettings", input, options);
  }

  /** Get sent topics */
  getSentTopics(input: OperationInput<"GetSentTopics"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetSentTopics">> {
    return this.transport.execute("GetSentTopics", input, options);
  }

  /** Get spam topics */
  getSpamTopics(input: OperationInput<"GetSpamTopics"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetSpamTopics">> {
    return this.transport.execute("GetSpamTopics", input, options);
  }

  /** Empty the spam box. Runs synchronously, so it can take a while on a large mailbox. */
  emptySpam(input: OperationInput<"EmptySpam"> = {}, options?: RequestOptions): Promise<OperationResponse<"EmptySpam">> {
    return this.transport.execute("EmptySpam", input, options);
  }

  /** Get trash topics */
  getTrashTopics(input: OperationInput<"GetTrashTopics"> = {}, options?: RequestOptions): Promise<OperationResponse<"GetTrashTopics">> {
    return this.transport.execute("GetTrashTopics", input, options);
  }

  /** Empty the trash. Runs synchronously, so it can take a while on a large mailbox. */
  emptyTrash(input: OperationInput<"EmptyTrash"> = {}, options?: RequestOptions): Promise<OperationResponse<"EmptyTrash">> {
    return this.transport.execute("EmptyTrash", input, options);
  }

  /** Get a topic */
  getTopic(input: OperationInput<"GetTopic">, options?: RequestOptions): Promise<OperationResponse<"GetTopic">> {
    return this.transport.execute("GetTopic", input, options);
  }

  /** Rename a topic. HEY normalizes a blank name to "No subject" and truncates
   * names to 1024 characters. Returns no content; read the topic to see the saved name.
   *
   * A topic merged into another is not renamed: HEY answers with a 303 to the topic it was
   * merged into, whose page would read as a success, so this follows no redirect and the 3xx
   * is an error carrying its status. */
  renameTopic(input: OperationInput<"RenameTopic">, options?: RequestOptions): Promise<OperationResponse<"RenameTopic">> {
    return this.transport.execute("RenameTopic", input, options);
  }

  /** Take a topic back out of a collection. A shadowed topic is left alone. Returns no content. */
  deleteTopicCollecting(input: OperationInput<"DeleteTopicCollecting">, options?: RequestOptions): Promise<OperationResponse<"DeleteTopicCollecting">> {
    return this.transport.execute("DeleteTopicCollecting", input, options);
  }

  /** File a topic into a collection. Returns no content.
   *
   * HEY's account guards answer a write for an account that needs attention with a 303 to an
   * account page; this follows no redirect, so the 3xx is an error carrying its status. */
  createTopicCollecting(input: OperationInput<"CreateTopicCollecting">, options?: RequestOptions): Promise<OperationResponse<"CreateTopicCollecting">> {
    return this.transport.execute("CreateTopicCollecting", input, options);
  }

  /** Add a note to a topic: a comment entry everyone with access to the thread sees,
   * and which HEY never emails to anyone. On a thread no one else can reach it is a
   * note to self. Answers the note as an entry of kind "comment", with its id,
   * topic_id and content, and who it reaches (visible_to, collection_only), as
   * GetTopicCommentAudience answers before posting.
   *
   * The content is HTML, as HEY's composer writes it, so escape plain text before
   * sending it. Blank content answers 422. */
  createTopicComment(input: OperationInput<"CreateTopicComment">, options?: RequestOptions): Promise<OperationResponse<"CreateTopicComment">> {
    return this.transport.execute("CreateTopicComment", input, options);
  }

  /** Who a note on a topic would reach, as HEY's composer shows it before posting:
   * nothing is written. The same answer CreateTopicComment gives with the note. */
  getTopicCommentAudience(input: OperationInput<"GetTopicCommentAudience">, options?: RequestOptions): Promise<OperationResponse<"GetTopicCommentAudience">> {
    return this.transport.execute("GetTopicCommentAudience", input, options);
  }

  /** Get entries for a topic */
  getTopicEntries(input: OperationInput<"GetTopicEntries">, options?: RequestOptions): Promise<OperationResponse<"GetTopicEntries">> {
    return this.transport.execute("GetTopicEntries", input, options);
  }

  /** Move a topic to another box.
   *
   * Answers 204 without moving anything when the acting user has no posting for the topic. */
  moveTopic(input: OperationInput<"MoveTopic">, options?: RequestOptions): Promise<OperationResponse<"MoveTopic">> {
    return this.transport.execute("MoveTopic", input, options);
  }

  /** Stop push notifications for a thread. Turning off a bell that is already off changes
   * nothing. Returns no content. */
  disableTopicNotificationBell(input: OperationInput<"DisableTopicNotificationBell">, options?: RequestOptions): Promise<OperationResponse<"DisableTopicNotificationBell">> {
    return this.transport.execute("DisableTopicNotificationBell", input, options);
  }

  /** Whether the caller's bell is on for a thread. A thread the caller isn't on, such as one in
   * an account's catch-all net, is not found. */
  getTopicNotificationBell(input: OperationInput<"GetTopicNotificationBell">, options?: RequestOptions): Promise<OperationResponse<"GetTopicNotificationBell">> {
    return this.transport.execute("GetTopicNotificationBell", input, options);
  }

  /** Get a push notification for each new message on a thread. Turning on a bell that is
   * already on changes nothing. Returns no content. */
  enableTopicNotificationBell(input: OperationInput<"EnableTopicNotificationBell">, options?: RequestOptions): Promise<OperationResponse<"EnableTopicNotificationBell">> {
    return this.transport.execute("EnableTopicNotificationBell", input, options);
  }

  /** Whether a thread is shared with a public link, and the link */
  getTopicPublication(input: OperationInput<"GetTopicPublication">, options?: RequestOptions): Promise<OperationResponse<"GetTopicPublication">> {
    return this.transport.execute("GetTopicPublication", input, options);
  }

  /** Delete one thread from Spam, as emptying Spam does for each of its threads. A thread that has
   * left Spam since (marked not spam, say) is left alone, and the call still succeeds, so a
   * client can delete exactly the threads the person saw in Spam and nothing that arrived later. */
  deleteSpamTopic(input: OperationInput<"DeleteSpamTopic">, options?: RequestOptions): Promise<OperationResponse<"DeleteSpamTopic">> {
    return this.transport.execute("DeleteSpamTopic", input, options);
  }

  /** Restore a topic from the trash or the catch-all. The entries trashed with it come back
   * too, a draft among them as a draft.
   *
   * Open-world: a draft keeps its schedule in the trash, so a restored scheduled draft goes
   * when it comes due; a scoped token needs send for that, as well as write. Not resent after a
   * failure, as no open-world write is. Unlike RestoreEntry, this does not first settle a send
   * Undo Send holds: a held message DeleteMessage trashed comes back a draft with its send still
   * pending, and HEY sends it when the hold ends. Restore such a message with RestoreEntry first. */
  restoreTopic(input: OperationInput<"RestoreTopic">, options?: RequestOptions): Promise<OperationResponse<"RestoreTopic">> {
    return this.transport.execute("RestoreTopic", input, options);
  }

  /** Mark a topic as not spam. HEY makes the thread active from whatever status it is in, the
   * trash included, approves its sender for everyone who can see it, and releases every other
   * spam thread from that sender that the caller can see. A thread already active is left as
   * it is. Marking a thread that was spam can also excuse its sender from the mail-analysis
   * warnings this message raised, so later mail from them is not flagged the same way.
   *
   * Open-world: a thread brought out of the trash can hold a draft scheduled to send, which
   * HEY holds back only while its thread is in the trash, so the draft goes when it comes
   * due. Not resent after a failure, as no open-world write is. Not destructive: marking the
   * thread spam again (MarkEntrySpam) puts it back, and screening the sender out reverses the
   * approval. */
  markTopicHam(input: OperationInput<"MarkTopicHam">, options?: RequestOptions): Promise<OperationResponse<"MarkTopicHam">> {
    return this.transport.execute("MarkTopicHam", input, options);
  }

  /** Trash a topic.
   *
   * A shared topic redirects to the removal confirmation page unless confirm_destroy is set,
   * so always pass it when trashing something that might be shared. HEY answers a trashing
   * with 204. No SDK follows a write's redirect, so the generated operation answers the
   * confirmation redirect as an API error carrying its status, and the Go, Rust, Kotlin and
   * Swift conveniences as a usage error asking for confirm_destroy. */
  trashTopic(input: OperationInput<"TrashTopic">, options?: RequestOptions): Promise<OperationResponse<"TrashTopic">> {
    return this.transport.execute("TrashTopic", input, options);
  }

  /** Call back the last message the caller sent on a topic, while Undo Send still holds it
   * (Topics::UndoSendsController#create). The message returns to Drafts, unsent. HEY picks
   * the message: the caller's last delayed entry on the topic, which need not be the one a
   * caller has in mind when two were sent to one thread within the delay. A reply that broke
   * out into a thread of its own is called back on that thread, the one SentMessage's
   * topic_id names. It goes back to the thread it answered while the caller can still see that
   * thread, and the breakout thread is deleted once that leaves it empty; otherwise it stays a
   * draft on the breakout thread.
   *
   * HEY answers a success with a redirect and no body, 303 to the draft: /messages/{entryId}/edit
   * for a new message, /topics/{topicId}?expanded_draft={entryId} for a reply. That Location
   * is the only place HEY names the entry it called back. No SDK follows a write's redirect,
   * so the generated method answers the 303 as an API error whose status is 303, and that
   * status is the undo having gone through; the Go, Rust, Kotlin and Swift conveniences read
   * its Location and answer the entry.
   * With nothing left to call back (the delay ran out and the message went, or none was held)
   * HEY answers 400 and changes nothing. A scoped token needs write.
   *
   * Never sent again after a failure: a second undo calls back the next delayed entry. */
  undoTopicSend(input: OperationInput<"UndoTopicSend">, options?: RequestOptions): Promise<OperationResponse<"UndoTopicSend">> {
    return this.transport.execute("UndoTopicSend", input, options);
  }

  /** The workflows a topic is on, most recently added first, each with the stage the topic is on. */
  listTopicWorkflows(input: OperationInput<"ListTopicWorkflows">, options?: RequestOptions): Promise<OperationResponse<"ListTopicWorkflows">> {
    return this.transport.execute("ListTopicWorkflows", input, options);
  }

  /** Take a topic off a workflow. Returns no content. */
  deleteWorkflowStaging(input: OperationInput<"DeleteWorkflowStaging">, options?: RequestOptions): Promise<OperationResponse<"DeleteWorkflowStaging">> {
    return this.transport.execute("DeleteWorkflowStaging", input, options);
  }

  /** Move a staged topic to a workflow stage. */
  moveWorkflowStaging(input: OperationInput<"MoveWorkflowStaging">, options?: RequestOptions): Promise<OperationResponse<"MoveWorkflowStaging">> {
    return this.transport.execute("MoveWorkflowStaging", input, options);
  }

  /** Add a topic to a workflow, in the given stage or, without one, the first stage. Adding a
   * topic already in the workflow leaves it where it is. */
  createWorkflowStaging(input: OperationInput<"CreateWorkflowStaging">, options?: RequestOptions): Promise<OperationResponse<"CreateWorkflowStaging">> {
    return this.transport.execute("CreateWorkflowStaging", input, options);
  }

  /** The workflows on every account you can reach, alphabetically. Each carries its account_id. */
  listWorkflows(input: OperationInput<"ListWorkflows"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListWorkflows">> {
    return this.transport.execute("ListWorkflows", input, options);
  }

  /** Create a workflow with one Untitled stage. Without an account_id, HEY uses your first account.
   *
   * HEY's account guards answer a write for an account that needs attention with a 303 to an
   * account page; this follows no redirect, so the 3xx is an error carrying its status. */
  createWorkflow(input: OperationInput<"CreateWorkflow">, options?: RequestOptions): Promise<OperationResponse<"CreateWorkflow">> {
    return this.transport.execute("CreateWorkflow", input, options);
  }

  /** Delete a workflow and its stages. The threads on it are left alone. Returns no content. */
  deleteWorkflow(input: OperationInput<"DeleteWorkflow">, options?: RequestOptions): Promise<OperationResponse<"DeleteWorkflow">> {
    return this.transport.execute("DeleteWorkflow", input, options);
  }

  /** A workflow with its stages */
  getWorkflow(input: OperationInput<"GetWorkflow">, options?: RequestOptions): Promise<OperationResponse<"GetWorkflow">> {
    return this.transport.execute("GetWorkflow", input, options);
  }

  /** Rename a workflow. Returns no content. */
  updateWorkflow(input: OperationInput<"UpdateWorkflow">, options?: RequestOptions): Promise<OperationResponse<"UpdateWorkflow">> {
    return this.transport.execute("UpdateWorkflow", input, options);
  }

  /** Move a stage to a position among the workflow's stages, counting from 0. Returns no content. */
  moveWorkflowStage(input: OperationInput<"MoveWorkflowStage">, options?: RequestOptions): Promise<OperationResponse<"MoveWorkflowStage">> {
    return this.transport.execute("MoveWorkflowStage", input, options);
  }

  /** Add a stage at the end of a workflow. Without a name, HEY names it Untitled. */
  createWorkflowStage(input: OperationInput<"CreateWorkflowStage">, options?: RequestOptions): Promise<OperationResponse<"CreateWorkflowStage">> {
    return this.transport.execute("CreateWorkflowStage", input, options);
  }

  /** Delete a workflow stage. The threads on it leave the workflow. Returns no content. */
  deleteWorkflowStage(input: OperationInput<"DeleteWorkflowStage">, options?: RequestOptions): Promise<OperationResponse<"DeleteWorkflowStage">> {
    return this.transport.execute("DeleteWorkflowStage", input, options);
  }

  /** A workflow stage and the threads on it, in the order the stage shows them. */
  getWorkflowStage(input: OperationInput<"GetWorkflowStage">, options?: RequestOptions): Promise<OperationResponse<"GetWorkflowStage">> {
    return this.transport.execute("GetWorkflowStage", input, options);
  }

  /** Rename a workflow stage. Returns no content. */
  updateWorkflowStage(input: OperationInput<"UpdateWorkflowStage">, options?: RequestOptions): Promise<OperationResponse<"UpdateWorkflowStage">> {
    return this.transport.execute("UpdateWorkflowStage", input, options);
  }

  /** Move a staged topic to a position on a stage, counting from 0. The stage may be another
   * of the workflow's stages. Returns no content. */
  repositionWorkflowStaging(input: OperationInput<"RepositionWorkflowStaging">, options?: RequestOptions): Promise<OperationResponse<"RepositionWorkflowStaging">> {
    return this.transport.execute("RepositionWorkflowStaging", input, options);
  }

  /** Take every thread you can reach off a workflow stage. Threads you can't reach stay.
   * Returns no content. */
  clearWorkflowStage(input: OperationInput<"ClearWorkflowStage">, options?: RequestOptions): Promise<OperationResponse<"ClearWorkflowStage">> {
    return this.transport.execute("ClearWorkflowStage", input, options);
  }

  /** The person's HEY World lists, each with how many posts and confirmed subscribers it has. */
  listWorldLists(input: OperationInput<"ListWorldLists"> = {}, options?: RequestOptions): Promise<OperationResponse<"ListWorldLists">> {
    return this.transport.execute("ListWorldLists", input, options);
  }

  /** One HEY World list: the author, the pinned posts, then a page of the rest, newest first. The
   * list is named by its author's address, dot and all, so the path takes no `.json`: the JSON
   * comes from the Accept header, and the next page from the Link header. */
  getWorldList(input: OperationInput<"GetWorldList">, options?: RequestOptions): Promise<OperationResponse<"GetWorldList">> {
    return this.transport.execute("GetWorldList", input, options);
  }

  /** Delete a post from HEY World. Returns no content. */
  deleteWorldPost(input: OperationInput<"DeleteWorldPost">, options?: RequestOptions): Promise<OperationResponse<"DeleteWorldPost">> {
    return this.transport.execute("DeleteWorldPost", input, options);
  }

  /** A post of the person's, with its content as HEY World shows it. */
  getWorldPost(input: OperationInput<"GetWorldPost">, options?: RequestOptions): Promise<OperationResponse<"GetWorldPost">> {
    return this.transport.execute("GetWorldPost", input, options);
  }

  /** Change a post's subject or content and read it back. HEY World shows the change within a
   * minute. A refusal is a 422 with the reasons by field. */
  updateWorldPost(input: OperationInput<"UpdateWorldPost">, options?: RequestOptions): Promise<OperationResponse<"UpdateWorldPost">> {
    return this.transport.execute("UpdateWorldPost", input, options);
  }

  /** A post's subject and content as its editor takes them, for UpdateWorldPost. */
  getWorldPostEdit(input: OperationInput<"GetWorldPostEdit">, options?: RequestOptions): Promise<OperationResponse<"GetWorldPostEdit">> {
    return this.transport.execute("GetWorldPostEdit", input, options);
  }

  /** Unpin a post on HEY World. Returns no content. */
  deleteWorldPostPin(input: OperationInput<"DeleteWorldPostPin">, options?: RequestOptions): Promise<OperationResponse<"DeleteWorldPostPin">> {
    return this.transport.execute("DeleteWorldPostPin", input, options);
  }

  /** Pin a post to the top of its list on HEY World. Returns no content. */
  createWorldPostPin(input: OperationInput<"CreateWorldPostPin">, options?: RequestOptions): Promise<OperationResponse<"CreateWorldPostPin">> {
    return this.transport.execute("CreateWorldPostPin", input, options);
  }
}
