// This file is auto-generated. DO NOT EDIT.

import { TaskCommentSearchQuery } from './task-comment-api';

export type TaskReservationSearchQuery = {
    // attemptId (string) search options
    attemptIdEq?: string;
    attemptIdNe?: string;
    attemptIdGt?: string;
    attemptIdGte?: string;
    attemptIdLt?: string;
    attemptIdLte?: string;
    attemptIdIn?: string[];
    attemptIdNin?: string[];
    attemptIdExists?: boolean;
    attemptIdLike?: string;
    attemptIdNlike?: string;
    // detail (TaskComment) search options
    detail?: TaskCommentSearchQuery;
}
