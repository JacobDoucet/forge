// This file is auto-generated. DO NOT EDIT.

import { TaskComment, TaskCommentProjection } from './task-comment-model';

export type TaskReservation = {
  attemptId?: string;
  detail?: TaskComment;
}

export type TaskReservationProjection = {
    attemptId?: boolean;
    detail?: boolean;
		detailFields?: TaskCommentProjection;
}

export type TaskReservationSortParams = {
}
