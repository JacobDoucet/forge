// This file is auto-generated. DO NOT EDIT.

import { Task, TaskProjection } from './task-model';
import { ActorTraceSearchQuery } from './actor-trace-api';
import { TaskCommentSearchQuery } from './task-comment-api';
import { TaskReservationSearchQuery } from './task-reservation-api';
import { TaskPriority } from './task-priority-enum';
import { TaskStatus } from './task-status-enum';

export type TaskWithRefs = {
    task: Task;
}

export type TaskWithRefsProjection = TaskProjection & {
}

export type SelectTaskByIdQuery = {
    id: string;
}

export type TaskSearchQuery = {
    // id (Ref<Task>) search options
    idEq?: string;
    idIn?: string[];
    idNin?: string[];
    idExists?: boolean;
    // assigneeId (string) search options
    assigneeIdEq?: string;
    assigneeIdNe?: string;
    assigneeIdGt?: string;
    assigneeIdGte?: string;
    assigneeIdLt?: string;
    assigneeIdLte?: string;
    assigneeIdIn?: string[];
    assigneeIdNin?: string[];
    assigneeIdExists?: boolean;
    assigneeIdLike?: string;
    assigneeIdNlike?: string;
    // comments (List<TaskComment>) search options
    comments?: TaskCommentSearchQuery;
    commentsEmpty?: boolean;
    // counter32 (int32) search options
    counter32Eq?: number;
    counter32Ne?: number;
    counter32Gt?: number;
    counter32Gte?: number;
    counter32Lt?: number;
    counter32Lte?: number;
    counter32In?: number[];
    counter32Nin?: number[];
    counter32Exists?: boolean;
    // counter64 (int64) search options
    counter64Eq?: number;
    counter64Ne?: number;
    counter64Gt?: number;
    counter64Gte?: number;
    counter64Lt?: number;
    counter64Lte?: number;
    counter64In?: number[];
    counter64Nin?: number[];
    counter64Exists?: boolean;
    // created (ActorTrace) search options
    created?: ActorTraceSearchQuery;
    // description (string) search options
    descriptionEq?: string;
    descriptionNe?: string;
    descriptionGt?: string;
    descriptionGte?: string;
    descriptionLt?: string;
    descriptionLte?: string;
    descriptionIn?: string[];
    descriptionNin?: string[];
    descriptionExists?: boolean;
    descriptionLike?: string;
    descriptionNlike?: string;
    // dueDate (timestamp) search options
    dueDateEq?: string;
    dueDateNe?: string;
    dueDateGt?: string;
    dueDateGte?: string;
    dueDateLt?: string;
    dueDateLte?: string;
    dueDateIn?: string[];
    dueDateNin?: string[];
    dueDateExists?: boolean;
    // latestComment (TaskComment) search options
    latestComment?: TaskCommentSearchQuery;
    // priority (TaskPriority) search options
    priorityEq?: TaskPriority;
    priorityNe?: TaskPriority;
    priorityGt?: TaskPriority;
    priorityGte?: TaskPriority;
    priorityLt?: TaskPriority;
    priorityLte?: TaskPriority;
    priorityIn?: TaskPriority[];
    priorityNin?: TaskPriority[];
    priorityExists?: boolean;
    // requiredTags (List<string>) search options
    requiredTagsEq?: string;
    requiredTagsNe?: string;
    requiredTagsGt?: string;
    requiredTagsGte?: string;
    requiredTagsLt?: string;
    requiredTagsLte?: string;
    requiredTagsIn?: string[];
    requiredTagsNin?: string[];
    requiredTagsExists?: boolean;
    requiredTagsLike?: string;
    requiredTagsNlike?: string;
    requiredTagsEmpty?: boolean;
    // reservation (TaskReservation) search options
    reservation?: TaskReservationSearchQuery;
    // restrictedNote (string) search options
    restrictedNoteEq?: string;
    restrictedNoteNe?: string;
    restrictedNoteGt?: string;
    restrictedNoteGte?: string;
    restrictedNoteLt?: string;
    restrictedNoteLte?: string;
    restrictedNoteIn?: string[];
    restrictedNoteNin?: string[];
    restrictedNoteExists?: boolean;
    restrictedNoteLike?: string;
    restrictedNoteNlike?: string;
    // status (TaskStatus) search options
    statusEq?: TaskStatus;
    statusNe?: TaskStatus;
    statusGt?: TaskStatus;
    statusGte?: TaskStatus;
    statusLt?: TaskStatus;
    statusLte?: TaskStatus;
    statusIn?: TaskStatus[];
    statusNin?: TaskStatus[];
    statusExists?: boolean;
    // tags (List<string>) search options
    tagsEq?: string;
    tagsNe?: string;
    tagsGt?: string;
    tagsGte?: string;
    tagsLt?: string;
    tagsLte?: string;
    tagsIn?: string[];
    tagsNin?: string[];
    tagsExists?: boolean;
    tagsLike?: string;
    tagsNlike?: string;
    tagsEmpty?: boolean;
    // title (string) search options
    titleEq?: string;
    titleNe?: string;
    titleGt?: string;
    titleGte?: string;
    titleLt?: string;
    titleLte?: string;
    titleIn?: string[];
    titleNin?: string[];
    titleExists?: boolean;
    titleLike?: string;
    titleNlike?: string;
    // updated (ActorTrace) search options
    updated?: ActorTraceSearchQuery;
    // updatedByUser (ActorTrace) search options
    updatedByUser?: ActorTraceSearchQuery;
}
