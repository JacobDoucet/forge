// This file is auto-generated. DO NOT EDIT.

import { ActorTrace, ActorTraceProjection } from './actor-trace-model';
import { TaskComment, TaskCommentProjection } from './task-comment-model';
import { TaskReservation, TaskReservationProjection } from './task-reservation-model';
import { TaskPriority } from './task-priority-enum';
import { TaskStatus } from './task-status-enum';

export type Task = {
  id?: string;
  assigneeId?: string;
  comments?: TaskComment[];
  counter32?: number;
  counter64?: number;
  created?: ActorTrace;
  description?: string;
  dueDate?: string;
  latestComment?: TaskComment;
  priority?: TaskPriority;
  requiredTags?: string[];
  reservation?: TaskReservation;
  restrictedNote?: string;
  status?: TaskStatus;
  tags?: string[];
  title?: string;
  updated?: ActorTrace;
  updatedByUser?: ActorTrace;
}

export type TaskProjection = {
    id?: boolean;
    assigneeId?: boolean;
    comments?: boolean;
		commentsFields?: TaskCommentProjection;
    counter32?: boolean;
    counter64?: boolean;
    created?: boolean;
		createdFields?: ActorTraceProjection;
    description?: boolean;
    dueDate?: boolean;
    latestComment?: boolean;
		latestCommentFields?: TaskCommentProjection;
    priority?: boolean;
    requiredTags?: boolean;
    reservation?: boolean;
		reservationFields?: TaskReservationProjection;
    restrictedNote?: boolean;
    status?: boolean;
    tags?: boolean;
    title?: boolean;
    updated?: boolean;
		updatedFields?: ActorTraceProjection;
    updatedByUser?: boolean;
		updatedByUserFields?: ActorTraceProjection;
}

export type TaskSortParams = {
    assigneeId?: -1 | 1;
    createdActorId?: -1 | 1;
    createdActorType?: -1 | 1;
    createdAt?: -1 | 1;
    status?: -1 | 1;
    title?: -1 | 1;
    updatedAt?: -1 | 1;
}
